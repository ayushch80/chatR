# chatR Tool Call System Documentation

This document describes the structure and usage of tool calls implemented in chatR.

## XML Structure

Tool calls sent by the assistant (or mocked using the `/debug` command) are formatted using structured XML blocks within the message content:

```xml
<tool_call>
  <name>[tool-name]</name>
  <args>
    <[arg-name]>[arg-value]</[arg-name]>
  </args>
  <body>[body-content]</body>
</tool_call>
```

---

## Implemented Tool Calls

### 1. `run-command`
Runs a command using the platform shell (`cmd.exe /C` on Windows, `bash -c` on Unix/macOS).

#### Structure
* **Name**: `run-command`
* **Arguments**:
  * `timeout` (optional): The execution timeout in seconds. If the command runs longer than this, it will be automatically terminated by the system.
* **Body**: The shell command string to be executed.

#### Example XML
```xml
<tool_call>
  <name>run-command</name>
  <args>
    <timeout>10</timeout>
  </args>
  <body>go build -o app.exe ./cmd/chatr</body>
</tool_call>
```

#### Interaction
* **Interactive Terminal**: Press `Ctrl+T` to stream input directly to the process's standard input (supporting arrow keys, letters, backspace, etc.) and view live stdout/stderr. Press `Esc` to return.
* **Aborting**: Press `Ctrl+C` to terminate the running process.
* **Expand/Collapse**: Press `Ctrl+O` to toggle expanding or collapsing all tool call outputs in the chat history.

---

### 2. `help`
Gets descriptive help for available tool calls.

#### Structure
* **Name**: `help`
* **Arguments**:
  * `tool` (optional): The name of the specific tool to get detailed help for.

#### Example XML
```xml
<help>
  <tool>run-command</tool>
</help>
```
or to get general help:
```xml
<help></help>
```

### 3. `write-file`
Writes contents directly to a file on the user's system (creating parent directories automatically if they don't exist).

#### Structure
* **XML Tag**: `<write-file type="[relative|absolute]" path="[path]">`
* **Arguments (Attributes)**:
  * `path` (required): The path to the target file.
  * `type` (optional): `'relative'` (default, relative to working directory) or `'absolute'`.
* **Body**: The content to be written into the file.

#### Example XML
```xml
<write-file type="relative" path="src/main.js">
console.log("hello world");
</write-file>
```

---

### 4. `delete-file`
Deletes a file on the user's system.

#### Structure
* **XML Tag**: `<delete-file type="[relative|absolute]" path="[path]">`
* **Arguments (Attributes)**:
  * `path` (required): The path to the file to be deleted.
  * `type` (optional): `'relative'` (default) or `'absolute'`.

#### Example XML
```xml
<delete-file type="relative" path="temp.log" />
```
or
```xml
<delete-file type="relative" path="temp.log"></delete-file>
```

---

## Safety Controls (`<safe>` tag)

Any blocks of XML representing tool calls or help requests enclosed in `<safe> ... </safe>` tags will not be executed or processed. The tags themselves are stripped from rendering in the message bubbles, but their contents are preserved as static text.

#### Example XML
```xml
<safe>
  <tool_call>
    <name>run-command</name>
    <body>ls -la</body>
  </tool_call>
</safe>
```
The command `ls -la` inside the safe block will not run.

---

## Tool Call Placement & Execution Rules

1. **Placement**: All tool call blocks (`<tool_call>` or `<help>`) must be positioned at the **very end** of assistant responses. Any content following a tool call XML block is stripped during UI rendering and will not be displayed to the user.
2. **Error Handling**: Invoking undefined or unsupported tools will immediately return a `toolFinishedMsg` with a syntax validation error (e.g. `Unknown tool "name". Available tools: run-command, help.`) to provide quick correction feedback.
3. **Verified Execution**: Tool calls are parsed and executed only after message transmission is fully completed and verified by the content script.
4. **Nested Tag Handling**: The XML parser isolates each `<tool_call>` block and uses greedy parsing for the `<body>` element. This allows embedding code containing nested XML or HTML tags (such as `<body>` and `</body>` tags in index.html creation) without prematurely terminating the parsed command body.


