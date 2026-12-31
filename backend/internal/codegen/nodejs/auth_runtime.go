package nodejs

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

// authJWTConfig describes how generated HTTP handlers verify bearer tokens before
// invoking a configured auth action. Roles are derived exclusively from verified
// JWT claims; request headers such as x-roles are never trusted.
type authJWTConfig struct {
	SecretKey      string   `json:"secretKey"`
	Algorithm      string   `json:"algorithm"`
	Typ            string   `json:"typ,omitempty"`
	Issuer         string   `json:"issuer,omitempty"`
	Audience       string   `json:"audience,omitempty"`
	RequiredClaims []string `json:"requiredClaims,omitempty"`
}

func hasProtectedAuthHandler(proj ir.IRProject) bool {
	for _, h := range proj.Handlers {
		if strings.TrimSpace(h.AuthActionID) == "" {
			continue
		}
		for _, op := range h.Ops {
			if !op.AllowAnonymous {
				return true
			}
		}
	}
	return false
}

func findJWTSecretEnv(proj ir.IRProject) string {
	for _, ev := range proj.Environments {
		key := strings.ToUpper(ir.ToSnake(ev.Name))
		if key == "JWT_SECRET" {
			return key
		}
	}
	return ""
}

func authJWTConfigForFlow(proj ir.IRProject, authSA ir.IRFlow, hasAuth bool) authJWTConfig {
	cfg := authJWTConfig{
		SecretKey: findJWTSecretEnv(proj),
		Algorithm: "HS256",
	}
	if !hasAuth {
		return cfg
	}
	for _, n := range authSA.Nodes {
		op := strings.ToLower(strings.TrimSpace(n.Props["operation"]))
		if n.Type != "crypto" || (op != "verifyjwt" && op != "verifyjwt ") {
			continue
		}
		if secretEnvID := strings.TrimSpace(n.Props["secretEnvId"]); secretEnvID != "" {
			if env, ok := proj.FindEnvVar(secretEnvID); ok {
				if vis := ir.NormalizeEnvVisibility(string(env.Visibility), env.Name, proj.Kind); vis != ir.EnvVisibilityPublic {
					if key := strings.ToUpper(ir.ToSnake(env.Name)); key != "" {
						cfg.SecretKey = key
					}
				}
			}
		}
		if alg, ok := canonicalJWTAlgorithm(n.Props["algorithm"]); ok {
			cfg.Algorithm = alg
		}
		cfg.Typ = strings.TrimSpace(n.Props["typ"])
		cfg.Issuer = strings.TrimSpace(n.Props["issuer"])
		if aud := strings.TrimSpace(n.Props["audience"]); aud != "" {
			cfg.Audience = aud
		}
		if claims := parseRequiredClaimsProp(n.Props["requiredClaims"]); len(claims) > 0 {
			cfg.RequiredClaims = claims
		}
		break
	}
	return cfg
}

func authJWTConfigJSON(proj ir.IRProject, h ir.IRHandler) string {
	authSA, hasAuth := proj.FindServerAction(h.AuthActionID)
	cfg := authJWTConfigForFlow(proj, authSA, hasAuth)
	raw, err := json.Marshal(cfg)
	if err != nil {
		return `{"secretKey":"","algorithm":"HS256"}`
	}
	return string(raw)
}

func emitNodeInfraAuth() string {
	return ir.GeneratedHeader + `import { executeCrypto } from "./expr.js";
import { UnauthorizedError } from "./problem.js";

export interface AuthJWTConfig {
  secretKey: string;
  algorithm: string;
  typ?: string;
  issuer?: string;
  audience?: string;
  requiredClaims?: string[];
}

export interface VerifiedBearer {
  token: string;
  roles: string[];
}

function bearerTokenFromHeader(authorization: unknown): string {
  const raw = Array.isArray(authorization) ? authorization[0] : authorization;
  if (typeof raw !== "string") {
    return "";
  }
  const match = /^Bearer[ \t]+(.+)$/i.exec(raw.trim());
  return match ? match[1].trim() : "";
}

function rolesFromPayload(payload: Record<string, unknown>): string[] {
  const roles: string[] = [];
  const add = (value: unknown) => {
    if (typeof value !== "string") {
      return;
    }
    for (const part of value.split(",")) {
      const trimmed = part.trim();
      if (trimmed.length > 0) {
        roles.push(trimmed);
      }
    }
  };
  add(payload.roles);
  add(payload.role);
  if (Array.isArray(payload.roles)) {
    for (const item of payload.roles) {
      add(item);
    }
  }
  return Array.from(new Set(roles));
}

export async function verifyBearerToken(
  authorization: unknown,
  config: AuthJWTConfig,
): Promise<VerifiedBearer> {
  const token = bearerTokenFromHeader(authorization);
  if (!token || !config.secretKey) {
    throw new UnauthorizedError("A valid bearer token is required.");
  }
  const secret = process.env[config.secretKey] ?? "";
  if (!secret) {
    throw new UnauthorizedError("Authentication is not configured.");
  }
  const result = await executeCrypto({
    operation: "verifyJwt",
    algorithm: config.algorithm,
    input: token,
    secret,
    ...(config.typ ? { typ: config.typ } : {}),
    ...(config.issuer ? { issuer: config.issuer } : {}),
    ...(config.audience ? { audience: config.audience } : {}),
    ...(config.requiredClaims?.length ? { requiredClaims: config.requiredClaims } : {}),
  });
  if (result.valid !== true || typeof result.payload !== "object" || result.payload === null) {
    throw new UnauthorizedError("A valid bearer token is required.");
  }
  return { token, roles: rolesFromPayload(result.payload as Record<string, unknown>) };
}

export function sortedRoleList(roles: readonly string[]): string[] {
  return Array.from(new Set(roles)).sort();
}
`
}

// AuthJWTConfigExpr exposes the generated handler JWT verification configuration for
// sibling generators (for example, Next.js route handlers) that share the Node runtime.
func AuthJWTConfigExpr(proj ir.IRProject, h ir.IRHandler) string {
	return authJWTConfigExpr(proj, h)
}

// AuthRequiredRoles returns the role names enforced by a configured auth action flow.
func AuthRequiredRoles(proj ir.IRProject, h ir.IRHandler) []string {
	authSA, ok := proj.FindServerAction(h.AuthActionID)
	if !ok {
		return nil
	}
	var roles []string
	seen := map[string]bool{}
	for _, n := range authSA.Nodes {
		if n.Type != "checkRole" {
			continue
		}
		name := proj.RoleNameByID(n.Props["roleId"])
		if name != "" && !seen[name] {
			seen[name] = true
			roles = append(roles, name)
		}
	}
	return roles
}

// authJWTConfigExpr returns a deterministic TypeScript object literal for the handler call.
func authJWTConfigExpr(proj ir.IRProject, h ir.IRHandler) string {
	authSA, hasAuth := proj.FindServerAction(h.AuthActionID)
	cfg := authJWTConfigForFlow(proj, authSA, hasAuth)
	var parts []string
	parts = append(parts, fmt.Sprintf("secretKey: %q", cfg.SecretKey))
	parts = append(parts, fmt.Sprintf("algorithm: %q", cfg.Algorithm))
	if cfg.Typ != "" {
		parts = append(parts, fmt.Sprintf("typ: %q", cfg.Typ))
	}
	if cfg.Issuer != "" {
		parts = append(parts, fmt.Sprintf("issuer: %q", cfg.Issuer))
	}
	if cfg.Audience != "" {
		parts = append(parts, fmt.Sprintf("audience: %q", cfg.Audience))
	}
	if len(cfg.RequiredClaims) > 0 {
		claims := append([]string(nil), cfg.RequiredClaims...)
		sort.Strings(claims)
		quoted := make([]string, 0, len(claims))
		for _, c := range claims {
			quoted = append(quoted, fmt.Sprintf("%q", c))
		}
		parts = append(parts, "requiredClaims: ["+strings.Join(quoted, ", ")+"]")
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}
