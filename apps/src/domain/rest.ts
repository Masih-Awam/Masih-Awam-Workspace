import { createId, uniqueName } from "./ids";
import type { HttpMethod, RestConsumedElement, RestExposedElement, RestMethod } from "./model";

export const HTTP_METHODS: readonly HttpMethod[] = ["GET", "POST", "PUT", "PATCH", "DELETE"];

type WithMethods = RestExposedElement | RestConsumedElement;

export function addMethod<T extends WithMethods>(element: T): T {
  const method: RestMethod = {
    id: createId(),
    name: uniqueName(
      "Method",
      element.methods.map((entry) => entry.name),
    ),
    httpMethod: "GET",
    path: "/",
    actionId: "",
  };
  return { ...element, methods: [...element.methods, method] };
}

export function patchMethod<T extends WithMethods>(
  element: T,
  methodId: string,
  patch: Partial<Omit<RestMethod, "id">>,
): T {
  return {
    ...element,
    methods: element.methods.map((method) => (method.id === methodId ? { ...method, ...patch } : method)),
  };
}

export function removeMethod<T extends WithMethods>(element: T, methodId: string): T {
  return { ...element, methods: element.methods.filter((method) => method.id !== methodId) };
}
