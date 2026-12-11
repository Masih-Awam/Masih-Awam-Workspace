package ir

import (
	"path"
	"regexp"
	"strings"
	"unicode"
)

var nonAlnumRe = regexp.MustCompile(`[^A-Za-z0-9]+`)

func splitWords(s string) []string {
	cleaned := nonAlnumRe.ReplaceAllString(s, " ")
	var words []string
	for _, part := range strings.Fields(cleaned) {
		var cur strings.Builder
		for i, r := range part {
			if i > 0 && unicode.IsUpper(r) && !unicode.IsUpper(rune(part[i-1])) {
				if cur.Len() > 0 {
					words = append(words, cur.String())
					cur.Reset()
				}
			}
			cur.WriteRune(r)
		}
		if cur.Len() > 0 {
			words = append(words, cur.String())
		}
	}
	return words
}

func ToPascal(s string) string {
	words := splitWords(s)
	var b strings.Builder
	for _, w := range words {
		if len(w) == 0 {
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
	}
	if b.Len() == 0 {
		return "Item"
	}
	return b.String()
}

func ToCamel(s string) string {
	p := ToPascal(s)
	if len(p) == 0 {
		return "item"
	}
	return strings.ToLower(p[:1]) + p[1:]
}

func ToKebab(s string) string {
	words := splitWords(s)
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, "-")
}

func ToSnake(s string) string {
	words := splitWords(s)
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, "_")
}

func MapTSType(dt string) string {
	switch strings.ToLower(strings.TrimSpace(dt)) {
	case "integer", "longinteger", "long_integer", "decimal", "currency":
		return "number"
	case "boolean":
		return "boolean"
	case "date", "datetime", "date_time", "time", "text", "email", "phonenumber", "phone_number", "environment":
		return "string"
	case "binary":
		return "Uint8Array"
	case "identifier":
		return "number | string"
	case "list":
		return "unknown[]"
	case "record", "structure":
		return "Record<string, unknown>"
	default:
		return "string"
	}
}

func (ir IRProject) FindStructure(id string) (IRStructure, bool) {
	if id == "" {
		return IRStructure{}, false
	}
	for _, s := range ir.Structures {
		if s.ID == id {
			return s, true
		}
	}
	return IRStructure{}, false
}

func (ir IRProject) FindEntity(id string) (IREntity, bool) {
	if id == "" {
		return IREntity{}, false
	}
	for _, e := range ir.Entities {
		if e.ID == id {
			return e, true
		}
	}
	return IREntity{}, false
}

func (ir IRProject) RoleNameByID(id string) string {
	for _, r := range ir.RoleDefs {
		if r.ID == id {
			return r.Name
		}
	}
	return id
}

func (ir IRProject) FindServerAction(id string) (IRFlow, bool) {
	for _, sa := range ir.ServerActions {
		if sa.ID == id {
			return sa, true
		}
	}
	return IRFlow{}, false
}

func (ir IRProject) FindRepositoryAction(id string) (IRFlow, bool) {
	for _, ra := range ir.RepositoryActions {
		if ra.ID == id {
			return ra, true
		}
	}
	return IRFlow{}, false
}

func (ir IRProject) FindWorkflow(id string) (IRFlow, bool) {
	for _, wf := range ir.Workflows {
		if wf.ID == id {
			return wf, true
		}
	}
	return IRFlow{}, false
}

func (ir IRProject) FindEnvVar(id string) (IREnvVar, bool) {
	for _, ev := range ir.Environments {
		if ev.ID == id {
			return ev, true
		}
	}
	return IREnvVar{}, false
}

func (ir IRProject) EntityIdentifierTSType(entityID string) string {
	ent, ok := ir.FindEntity(entityID)
	if !ok {
		return "number | string"
	}
	for _, a := range ent.Attributes {
		if strings.EqualFold(a.Name, "id") {
			return MapTSType(a.DataType)
		}
	}
	return "number"
}

func MapSQLType(dt, engine string) string {
	switch strings.ToLower(strings.TrimSpace(dt)) {
	case "integer":
		return "INTEGER"
	case "longinteger":
		return "BIGINT"
	case "decimal", "currency":
		return "NUMERIC(18,2)"
	case "boolean":
		if engine == "mysql" || engine == "mariadb" {
			return "TINYINT(1)"
		}
		return "BOOLEAN"
	case "date":
		return "DATE"
	case "datetime":
		return "TIMESTAMP"
	default:
		return "TEXT"
	}
}

// FolderPath resolves a Studio folderId (including up to 2 levels of nesting) into a clean kebab-case subpath.
func (ir IRProject) FolderPath(folderID string) string {
	if folderID == "" {
		return ""
	}
	byID := make(map[string]IRFolder, len(ir.Folders))
	for _, f := range ir.Folders {
		byID[f.ID] = f
	}
	var parts []string
	seen := map[string]bool{}
	curID := folderID
	for curID != "" && !seen[curID] && len(parts) < 3 {
		seen[curID] = true
		f, ok := byID[curID]
		if !ok {
			break
		}
		slug := ToKebab(f.Name)
		if slug != "" {
			parts = append([]string{slug}, parts...)
		}
		curID = f.ParentID
	}
	return path.Join(parts...)
}

// JoinFilePath joins baseDir, optional folderSubpath, and fileName using clean forward slashes.
func JoinFilePath(baseDir, folderSubpath, fileName string) string {
	if folderSubpath == "" {
		return path.Join(baseDir, fileName)
	}
	return path.Join(baseDir, folderSubpath, fileName)
}

// RelativeImport computes an ESM-compatible relative import path (always starting with "./" or "../")
// from fromFilePath to targetFilePath (e.g. "src/repository/entities/hr/leave.repository.ts" -> "src/data/entities/hr/leave.entity.js").
func RelativeImport(fromFilePath, targetFilePath string) string {
	fromDir := path.Dir(fromFilePath)
	rel := relativePosix(fromDir, targetFilePath)
	if !strings.HasPrefix(rel, ".") {
		rel = "./" + rel
	}
	return rel
}

func relativePosix(fromDir, target string) string {
	fromParts := strings.Split(path.Clean(fromDir), "/")
	toParts := strings.Split(path.Clean(target), "/")
	common := 0
	for common < len(fromParts) && common < len(toParts) && fromParts[common] == toParts[common] {
		common++
	}
	var out []string
	for i := common; i < len(fromParts); i++ {
		if fromParts[i] != "." && fromParts[i] != "" {
			out = append(out, "..")
		}
	}
	out = append(out, toParts[common:]...)
	return strings.Join(out, "/")
}

// MergeDatabaseProject merges an imported Database project's engine, folders, entities, and structures into p.
func (p *IRProject) MergeDatabaseProject(dbIR IRProject) {
	if !p.HasExplicitDatabase && dbIR.DatabaseEngine != "" {
		p.DatabaseEngine = dbIR.DatabaseEngine
		if p.DatabaseHost == "" {
			p.DatabaseHost = dbIR.DatabaseHost
		}
		if p.DatabasePort == 0 {
			p.DatabasePort = dbIR.DatabasePort
		}
		if p.DatabaseName == "" {
			p.DatabaseName = dbIR.DatabaseName
		}
		if p.DatabaseUser == "" {
			p.DatabaseUser = dbIR.DatabaseUser
		}
		if p.DatabaseSchema == "" {
			p.DatabaseSchema = dbIR.DatabaseSchema
		}
	}
	if p.DatabaseSourceID == "" {
		p.DatabaseSourceID = dbIR.ID
		p.DatabaseSourceName = dbIR.Name
	}

	extExists := false
	for _, existing := range p.ExternalDatabases {
		if existing.ID == dbIR.ID {
			extExists = true
			break
		}
	}
	if !extExists && dbIR.ID != "" {
		extEngine := dbIR.DatabaseEngine
		if extEngine == "" {
			extEngine = dbIR.StackID
		}
		if extEngine == "" {
			extEngine = "postgres"
		}
		p.ExternalDatabases = append(p.ExternalDatabases, IRExternalDatabase{
			ID:       dbIR.ID,
			Name:     dbIR.Name,
			Engine:   extEngine,
			Host:     dbIR.DatabaseHost,
			Port:     dbIR.DatabasePort,
			Database: dbIR.DatabaseName,
			Username: dbIR.DatabaseUser,
			Schema:   dbIR.DatabaseSchema,
		})
	}

	seenFolders := make(map[string]bool, len(p.Folders))
	for _, f := range p.Folders {
		seenFolders[f.ID] = true
	}
	for _, f := range dbIR.Folders {
		if f.ID != "" && !seenFolders[f.ID] {
			seenFolders[f.ID] = true
			p.Folders = append(p.Folders, f)
		}
	}

	importFolders := make(map[string]string)
	explicitEntityIDs := make(map[string]bool)
	hasWildcardImport := false
	for _, ref := range p.ImportedTables {
		if ref.ProjectID != dbIR.ID {
			continue
		}
		if ref.EntityID == "" {
			hasWildcardImport = true
			continue
		}
		explicitEntityIDs[ref.EntityID] = true
		if ref.FolderID != "" {
			importFolders[ref.EntityID] = ref.FolderID
		}
	}

	seenEntities := make(map[string]bool, len(p.Entities))
	for _, e := range p.Entities {
		seenEntities[strings.ToLower(e.Name)] = true
	}
	for _, e := range dbIR.Entities {
		if len(explicitEntityIDs) > 0 && !hasWildcardImport && !explicitEntityIDs[e.ID] {
			continue
		}
		key := strings.ToLower(e.Name)
		if key != "" && !seenEntities[key] {
			seenEntities[key] = true
			if fid, ok := importFolders[e.ID]; ok {
				e.FolderID = fid
			}
			p.Entities = append(p.Entities, e)
		}
	}

	seenStructures := make(map[string]bool, len(p.Structures))
	for _, s := range p.Structures {
		seenStructures[strings.ToLower(s.Name)] = true
	}
	for _, s := range dbIR.Structures {
		key := strings.ToLower(s.Name)
		if key != "" && !seenStructures[key] {
			seenStructures[key] = true
			p.Structures = append(p.Structures, s)
		}
	}
}

// HTMLEscapeText escapes text for safe embedding inside HTML/JSX elements and attributes.
func HTMLEscapeText(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return r.Replace(s)
}

// splitDataURL reads `data:<mime>;base64,<payload>`.
func splitDataURL(value string) (payload, mime string, ok bool) {
	rest, found := strings.CutPrefix(value, "data:")
	if !found {
		return "", "", false
	}
	head, body, found := strings.Cut(rest, ",")
	if !found || !strings.HasSuffix(head, ";base64") {
		return "", "", false
	}
	return body, strings.TrimSuffix(head, ";base64"), true
}

var assetNameChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// SafeAssetFileName is a file name that is safe on disk and in a URL, with an extension from the file or its type.
func SafeAssetFileName(fileName, name, mime string) string {
	base := strings.TrimSpace(fileName)
	if base == "" {
		base = name
	}
	base = assetNameChars.ReplaceAllString(path.Base(base), "-")
	base = strings.Trim(base, "-.")
	if base == "" {
		base = "asset"
	}
	if path.Ext(base) == "" {
		switch mime {
		case "image/png":
			base += ".png"
		case "image/jpeg":
			base += ".jpg"
		case "image/webp":
			base += ".webp"
		case "image/svg+xml":
			base += ".svg"
		case "image/gif":
			base += ".gif"
		case "font/woff2":
			base += ".woff2"
		case "video/mp4":
			base += ".mp4"
		case "video/webm":
			base += ".webm"
		case "model/gltf-binary":
			base += ".glb"
		case "model/gltf+json":
			base += ".gltf"
		}
	}
	return base
}
