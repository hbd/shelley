# jk

Natural language shell command generator. Type what you want to do, get a command, press Enter to run it.

## How it works

`jk` opens a terminal UI where you type a prompt in plain English. As you type, it streams a shell command from an LLM in real time (debounced). The generated command is syntax-checked with `bash -n` and scanned for dangerous patterns before you can run it. Press Enter to execute, or Tab to see a breakdown of what the command does.

A shell wrapper function handles execution so the command runs in your actual shell session (with access to your environment, aliases, and functions) rather than in a subprocess.

## Installation

Requires Go 1.24+.

```sh
go install github.com/hbd/shelley/cmd/jk@latest
```

Then add the shell wrapper to your rc file:

```sh
# Automatic (appends to .zshrc or .bashrc):
make setup

# Or manual:
eval "$(jk --init)"   # add this line to your .zshrc or .bashrc
```

The wrapper is required. Without it, `jk` cannot execute commands in your shell session.

## Configuration

### API key

Set one of these environment variables:

```sh
export SHELLEY_API_KEY="sk-..."
# or
export OPENAI_API_KEY="sk-..."
# or
export BASETEN_API_KEY="..."
```

### Config file

Optional. Place at `~/.config/shelley/config.toml`:

```toml
api_key = "..."
base_url = "https://inference.baseten.co/v1"
model = "zai-org/GLM-5"
```

### Environment variable overrides

| Variable | Default | Description |
|---|---|---|
| `SHELLEY_API_KEY` / `BASETEN_API_KEY` / `OPENAI_API_KEY` | (required) | API key |
| `SHELLEY_BASE_URL` | `https://inference.baseten.co/v1` | API base URL |
| `SHELLEY_MODEL` | `zai-org/GLM-5` | Model name |

Environment variables take precedence over the config file.

### Using other providers

Any OpenAI-compatible API works. Set `SHELLEY_BASE_URL` to point at your provider:

```sh
# Baseten
export BASETEN_API_KEY="..."
export SHELLEY_BASE_URL="https://inference.baseten.co/v1"
export SHELLEY_MODEL="your-model-id"

# Ollama
export SHELLEY_BASE_URL="http://localhost:11434/v1"
export SHELLEY_MODEL="llama3"

# Together AI
export SHELLEY_BASE_URL="https://api.together.xyz/v1"

# Any other OpenAI-compatible endpoint
export SHELLEY_BASE_URL="https://your-provider.com/v1"
```

## Usage

```sh
jk              # open the TUI, type a prompt
jk --fix        # re-run with error context after a failed command
jk --init       # print the shell wrapper (for eval)
```

### Keybindings

| Key | Action |
|---|---|
| Type text | Prompt input (streams command after a short pause) |
| Enter | Execute the generated command (or force-submit prompt if no command yet) |
| Tab | Toggle command explanation (tree-style breakdown) |
| Esc | Cancel current command, return to editing |
| Up/Down | Browse prompt history |
| Ctrl+C | Quit |

### Error recovery with --fix

When a command fails, the wrapper saves the command and exit code. Run `jk --fix` to re-open with error context so the LLM can generate a corrected command. The original prompt is restored automatically.

## Features

- **Streaming generation** -- command appears token-by-token as the LLM responds
- **Debounced input** -- waits briefly after you stop typing before sending to the LLM
- **Syntax validation** -- runs `bash -n` on the generated command before presenting it
- **Safety checks** -- flags dangerous patterns (`rm -rf /`, `mkfs`, `curl | sh`, fork bombs, etc.) and asks for confirmation
- **Tab to explain** -- press Tab to get a tree-style breakdown of the command's parts
- **Prompt history** -- browse previous prompts with arrow keys; stored in `~/.config/shelley/history.jsonl`
- **Shell context** -- gathers OS, shell, working directory, recent shell history, and directory tree to tailor commands
- **Error recovery** -- `--fix` mode passes the failed command and exit code to the LLM for correction

## Architecture

```
cmd/jk/       Entry point, shell wrapper definitions, --init and --fix handling
tui/          Bubbletea TUI: input, streaming display, key handling, explain
llm/          OpenAI-compatible client, system prompt construction
config/       Config file and environment variable loading
context/      Shell context gathering (OS, cwd, history, directory tree)
history/      Prompt/command history (JSONL persistence, browsing)
safety/       Dangerous command pattern detection
```

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).
