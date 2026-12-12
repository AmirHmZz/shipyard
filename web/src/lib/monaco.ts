import type { JSONSchema } from "monaco-yaml";

import { loader } from "@monaco-editor/react";
import "monaco-editor/esm/vs/editor/editor.all.js";
import "monaco-editor/esm/vs/basic-languages/yaml/yaml.contribution.js";
import * as monaco from "monaco-editor/esm/vs/editor/editor.api.js";
import { configureMonacoYaml } from "monaco-yaml";

import composeSchema from "./schemas/compose-spec.json";

// All language services run in bundled same-origin workers, including schemas.
self.MonacoEnvironment = {
  getWorker(_moduleId, label) {
    if (label === "yaml")
      return new Worker(new URL("./workers/yaml.ts", import.meta.url), {
        type: "module",
      });
    return new Worker(new URL("./workers/editor.ts", import.meta.url), {
      type: "module",
    });
  },
};
loader.config({ monaco });

const yaml = configureMonacoYaml(monaco, {
  enableSchemaRequest: false,
  completion: true,
  hover: true,
  validate: true,
  format: { enable: true, printWidth: 100, proseWrap: "preserve" },
  schemas: [
    {
      uri: "https://raw.githubusercontent.com/compose-spec/compose-spec/914ec15d1fa498969c0df5c1d672306db3256089/schema/compose-spec.json",
      fileMatch: ["**/compose.yaml"],
      schema: composeSchema as unknown as JSONSchema,
    },
  ],
});
if (import.meta.hot) import.meta.hot.dispose(() => yaml.dispose());

for (const dark of [false, true]) {
  monaco.editor.defineTheme(dark ? "shipyard-dark" : "shipyard-light", {
    base: dark ? "vs-dark" : "vs",
    inherit: true,
    rules: [
      { token: "", foreground: dark ? "DBE6F2" : "21324A" },
      { token: "tag", foreground: dark ? "8ABBFF" : "285EAA" },
      { token: "string", foreground: dark ? "83E1C7" : "087568" },
      { token: "number", foreground: dark ? "DFB586" : "945B22" },
      { token: "keyword", foreground: dark ? "C9B0E5" : "79549A" },
      {
        token: "comment",
        foreground: dark ? "92A6C0" : "5F7087",
        fontStyle: "italic",
      },
    ],
    colors: {
      "editor.background": dark ? "#0E1622" : "#F8FAFC",
      "editor.foreground": dark ? "#DBE6F2" : "#21324A",
      "editorGutter.background": dark ? "#0E1622" : "#F8FAFC",
      "editorLineNumber.foreground": dark ? "#8296AF" : "#6D7C92",
      "editorLineNumber.activeForeground": dark ? "#5CDEC1" : "#087568",
      "editor.lineHighlightBackground": dark ? "#172537" : "#ECF2F8",
      "editor.lineHighlightBorder": "#00000000",
      "editor.selectionBackground": dark ? "#214D54" : "#C8ECE6",
      "editor.inactiveSelectionBackground": dark ? "#23364B" : "#E0EAF4",
      "editorCursor.foreground": dark ? "#5CDEC1" : "#087568",
      "editorIndentGuide.background1": dark ? "#2A394C" : "#DFE5EC",
      "editorIndentGuide.activeBackground1": dark ? "#536984" : "#A2B2C7",
      "editorWidget.background": dark ? "#1B293B" : "#FFFFFF",
      "editorWidget.border": dark ? "#41546B" : "#C9D3DF",
      "editorSuggestWidget.background": dark ? "#1B293B" : "#FFFFFF",
      "editorSuggestWidget.border": dark ? "#41546B" : "#C9D3DF",
      "editorSuggestWidget.selectedBackground": dark ? "#193E41" : "#E3F4F0",
      "editorHoverWidget.background": dark ? "#1B293B" : "#FFFFFF",
      "editorHoverWidget.border": dark ? "#41546B" : "#C9D3DF",
      "scrollbarSlider.background": dark ? "#41546B70" : "#BDC9D670",
      "scrollbarSlider.hoverBackground": dark ? "#687F9AA0" : "#8194ABA0",
      "scrollbarSlider.activeBackground": dark ? "#687F9A" : "#8194AB",
      focusBorder: "#00000000",
    },
  });
}
