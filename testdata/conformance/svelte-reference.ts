import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";

const [installed, ...roots] = Bun.argv.slice(2);
if (installed === undefined || roots.length === 0) {
  throw new Error("usage: bun svelte-reference.ts <folder with svelte installed> <svelte checkout | sveltekit checkout | tokenizer tests>...");
}

const { parse, compile, VERSION } = await import(join(installed, "node_modules/svelte/src/compiler/index.js"));

const semantic = new Set([
  "animation_duplicate", "animation_invalid_placement", "animation_missing_key",
  "attribute_contenteditable_dynamic", "attribute_contenteditable_missing", "attribute_invalid_event_handler",
  "attribute_invalid_multiple", "attribute_invalid_sequence_expression", "attribute_invalid_type",
  "bind_group_invalid_expression", "bind_group_invalid_snippet_parameter", "bind_invalid_expression", "bind_invalid_name",
  "bind_invalid_parens", "bind_invalid_target", "bind_invalid_value", "bindable_invalid_location",
  "component_invalid_directive", "const_tag_cycle", "const_tag_invalid_expression", "const_tag_invalid_reference",
  "constant_assignment", "constant_binding", "debug_tag_invalid_arguments", "declaration_duplicate",
  "declaration_duplicate_module_import", "declaration_tag_invalid_type", "declaration_tag_no_legacy_mode",
  "derived_invalid_export", "dollar_binding_invalid", "dollar_prefix_invalid", "duplicate_class_field",
  "each_item_invalid_assignment", "effect_invalid_placement", "event_handler_invalid_component_modifier",
  "event_handler_invalid_modifier", "event_handler_invalid_modifier_combination", "experimental_async",
  "export_undefined", "global_reference_invalid", "host_invalid_placement", "illegal_await_expression",
  "illegal_element_attribute", "import_svelte_internal_forbidden", "incompatible_with_custom_renderer",
  "inspect_trace_generator", "inspect_trace_invalid_placement", "invalid_arguments_usage", "legacy_await_invalid",
  "legacy_export_invalid", "legacy_props_invalid", "legacy_reactive_statement_invalid", "legacy_rest_props_invalid",
  "let_directive_invalid_placement", "let_directive_snippet_conflict", "mixed_event_handler_syntaxes",
  "module_illegal_default_export", "props_duplicate", "props_id_invalid_placement", "props_illegal_name",
  "props_invalid_identifier", "props_invalid_pattern", "props_invalid_placement", "reactive_declaration_cycle",
  "render_tag_invalid_call_expression", "render_tag_invalid_expression", "render_tag_invalid_spread_argument",
  "rune_invalid_arguments", "rune_invalid_arguments_length", "rune_invalid_computed_property", "rune_invalid_name",
  "rune_invalid_spread", "rune_invalid_usage", "rune_missing_parentheses", "rune_removed", "rune_renamed",
  "runes_mode_invalid_import", "script_invalid_attribute_value", "script_invalid_context", "script_reserved_attribute",
  "slot_attribute_duplicate", "slot_attribute_invalid", "slot_attribute_invalid_placement", "slot_default_duplicate",
  "slot_element_invalid_attribute", "slot_element_invalid_name", "slot_element_invalid_name_default",
  "slot_snippet_conflict", "snippet_conflict", "snippet_invalid_export", "snippet_invalid_rest_parameter",
  "snippet_parameter_assignment", "snippet_shadowing_prop", "state_field_duplicate", "state_field_invalid_assignment",
  "state_invalid_export", "state_invalid_placement", "store_invalid_scoped_subscription", "store_invalid_subscription",
  "store_invalid_subscription_module", "style_directive_invalid_modifier", "svelte_body_illegal_attribute",
  "svelte_boundary_invalid_attribute", "svelte_boundary_invalid_attribute_value", "svelte_component_invalid_this",
  "svelte_component_missing_this", "svelte_element_missing_this", "svelte_fragment_invalid_attribute",
  "svelte_fragment_invalid_placement", "svelte_head_illegal_attribute", "svelte_self_invalid_placement",
  "textarea_invalid_content", "title_illegal_attribute", "title_invalid_content", "transition_conflict",
  "transition_duplicate", "typescript_invalid_feature",
]);

function isSemantic(code: string) {
  return semantic.has(code) || code === "internal" || code.startsWith("css_") || code.startsWith("options_") ||
    code.startsWith("svelte_options_");
}

function svelteFiles(root: string, found: Map<string, string>) {
  for (const entry of readdirSync(root, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name.startsWith(".")) continue;
    const path = join(root, entry.name);
    if (entry.isDirectory()) svelteFiles(path, found);
    else if (entry.isFile() && entry.name.endsWith(".svelte")) found.set(readFileSync(path, "utf-8"), path);
  }
}

function tokenizerInputs(root: string, found: Map<string, string>) {
  for (const file of readdirSync(root).filter((name) => name.endsWith(".test")).sort()) {
    const suite = JSON.parse(readFileSync(join(root, file), "utf-8"));
    for (const test of [...(suite.tests ?? []), ...(suite.xmlViolationTests ?? [])]) {
      if (!test.doubleEscaped && (test.initialStates ?? ["Data state"]).includes("Data state")) {
        found.set(test.input, join(root, file));
      }
    }
  }
}

function inputs() {
  const found = new Map<string, string>();
  for (const root of roots) {
    if (readdirSync(root).some((name) => name.endsWith(".test"))) tokenizerInputs(root, found);
    else svelteFiles(root, found);
  }
  return found;
}

function byteOffset(text: string, index: number) {
  return Buffer.byteLength(text.slice(0, index), "utf-8");
}

type Failure = { code: string; start: number; end: number; message: string; style: boolean };

function attempt(run: () => { warnings?: { code: string }[] } | void, source: string) {
  try {
    const result = run();
    return { failure: null, warnings: (result?.warnings ?? []).map((warning) => warning.code) };
  } catch (error: any) {
    const [start, end] = error?.position ?? [0, 0];
    const failure: Failure = {
      code: typeof error?.code === "string" ? error.code : "internal",
      start: byteOffset(source, start),
      end: byteOffset(source, Math.max(start, end)),
      message: String(error.message).split("\n")[0]!,
      style: false,
    };
    return { failure, warnings: [] };
  }
}

function withoutStyles(source: string) {
  return source.replace(/(<style\b[^>]*>)([\s\S]*?)(<\/style\s*>)/g,
    (_, open: string, body: string, close: string) => open + body.replace(/[^\n]/g, " ") + close);
}

function fromStyle(run: (source: string) => unknown, source: string, failure: Failure) {
  const blank = withoutStyles(source);
  if (blank === source) return false;
  const again = attempt(() => run(blank) as any, blank).failure;
  return again === null || again.code !== failure.code || again.start !== failure.start;
}

process.stderr.write(`svelte ${VERSION}\n`);

for (const [source, path] of inputs()) {
  const failures: Failure[] = [];
  const warnings = new Set<string>();
  for (const run of [
    (input: string) => parse(input, { modern: true }),
    (input: string) => compile(input, { generate: "client", filename: "Input.svelte" }),
    (input: string) => compile(input, { generate: "client", filename: "Input.svelte", runes: true }),
  ]) {
    const result = attempt(() => run(source), source);
    if (result.failure !== null) {
      result.failure.style = fromStyle(run, source, result.failure);
      failures.push(result.failure);
    }
    for (const code of result.warnings) warnings.add(code);
  }
  const syntax = failures.filter((failure) => !failure.style && !isSemantic(failure.code));
  const origin = roots.reduce((best, root) => {
    const candidate = relative(join(root, ".."), path);
    return candidate.length < best.length ? candidate : best;
  }, path);
  console.log(JSON.stringify({
    dialect: "svelte",
    source,
    errors: syntax.map((failure) => [failure.start, failure.end]),
    origin,
    failures,
    warnings: [...warnings].sort(),
  }));
}
