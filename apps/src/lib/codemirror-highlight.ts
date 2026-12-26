import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { tags } from "@lezer/highlight";

export const workspaceHighlightStyle = HighlightStyle.define([
  { tag: [tags.comment, tags.lineComment, tags.blockComment, tags.docComment], color: "var(--cm-comment)", fontStyle: "italic" },
  { tag: [tags.keyword, tags.controlKeyword, tags.definitionKeyword, tags.moduleKeyword, tags.modifier], color: "var(--cm-keyword)" },
  { tag: [tags.string, tags.special(tags.string), tags.regexp], color: "var(--cm-string)" },
  { tag: [tags.number, tags.integer, tags.float], color: "var(--cm-number)" },
  { tag: [tags.bool, tags.null, tags.atom, tags.self], color: "var(--cm-bool)" },
  { tag: [tags.propertyName, tags.definition(tags.propertyName)], color: "var(--cm-property)" },
  { tag: [tags.typeName, tags.className, tags.namespace, tags.standard(tags.typeName)], color: "var(--cm-type)" },
  { tag: [tags.function(tags.variableName), tags.function(tags.propertyName), tags.labelName], color: "var(--cm-function)" },
  { tag: [tags.variableName, tags.definition(tags.variableName)], color: "var(--cm-variable)" },
  { tag: [tags.operator, tags.operatorKeyword, tags.derefOperator], color: "var(--cm-operator)" },
  { tag: [tags.punctuation, tags.bracket, tags.separator], color: "var(--cm-punctuation)" },
  { tag: [tags.tagName, tags.angleBracket], color: "var(--cm-tag)" },
  { tag: tags.attributeName, color: "var(--cm-attr)" },
  { tag: tags.attributeValue, color: "var(--cm-string)" },
  { tag: [tags.meta, tags.processingInstruction, tags.annotation], color: "var(--cm-meta)" },
  { tag: tags.heading, color: "var(--cm-property)", fontWeight: "600" },
  { tag: [tags.link, tags.url], color: "var(--cm-function)", textDecoration: "underline" },
  { tag: tags.emphasis, fontStyle: "italic" },
  { tag: tags.strong, fontWeight: "600" },
  { tag: tags.invalid, color: "var(--cm-invalid)" },
]);

export const workspaceSyntaxHighlighting = syntaxHighlighting(workspaceHighlightStyle, { fallback: true });
