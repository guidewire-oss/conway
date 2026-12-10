# Assistant tool server (conway-mcp)

`conway-mcp` lets an AI assistant that can call tools read your Conway plans
and answer from them. It is a small program you run on your own machine. Your
assistant starts it, and it calls Conway's HTTP API with a read-only access
token you created. Behavior is defined by
specs/038-assistant-tool-server.md; tokens by specs/037-api-access-tokens.md.

## When to choose it

| You want | Use |
|----------|-----|
| The three guided answers inside Conway, no setup | The planning assistant in the app |
| Free-form questions, in the assistant you already use, with no model configured on the Conway server | This tool server |
| A script or report job | An access token and the HTTP API directly |

The assistant is the model. Conway sends it plan data only because you asked
it a question; nothing is sent to a provider by the Conway server.

## What it can and cannot do

It offers fifteen tools. All read or compute; none saves. Ten answer about your plans, one about your token, and four about Conway itself.

| Tool | Answers |
|------|---------|
| `whoami` | Whose token this is. A quick connection check |
| `list_plans` | The plans you can open, with ids. Each carries `access` (`owner`, `edit`, `comment` or `view`), and a plan shared with you names its owner as `sharedBy` |
| `get_plan` | A plan's saved inputs: teams, initiatives, settings |
| `get_schedule` | Computed start, finish and commit dates, fit, warnings and conflicts |
| `ask_plan` | Conway's guided answers: `schedule`, `changes` or `review` |
| `get_plan_score` | The plan score from 0 to 100 with its word, components and scope, and the reason each initiative and team counted as it did |
| `what_if` | Lead times and fit before and after levers such as added capacity or a deferral, and how they would move the plan score |
| `list_history` | A plan's history points: the working plan, checkpoints, agreements and named versions |
| `compare_history` | What changed between two history points |
| `list_agreements` | Saved agreements |
| `compare_to_agreement` | How today's schedule differs from an agreement |
| `about_conway` | What Conway is for, its planning model in brief, the version you are connected to and the sections of its guide |
| `define_term` | What a term means and how its value is derived: a word on the page, a field in a result such as `commitWeek`, or a mark in the Dependencies diagram. With no term, every term |
| `search_guide` | The guide sections that mention every word you ask for, best first, with an extract |
| `read_guide` | One section of the user guide as text |

The last four read the guide and glossary of the Conway you are connected to,
so the assistant explains the version you are using. Ask "what does the red
ring on a team mean?" or "how is load worked out?" and it looks the answer up
instead of guessing. They need Conway 0.3.3 or later; against an older Conway
they say so, and the plan tools keep working.

Limits:

- It cannot change a plan. The token is read-only and no tool sends a saving
  request. A what-if is computed and discarded.
- It sees the plans your account can open, with the roles your account has
  now. A token reads plans, its own identity and Conway's guide and glossary,
  and nothing else in Conway.
- `get_schedule` leaves out the week-by-week capacity grid unless the
  assistant asks for `detail`.
- One answer is at most 1 MiB. A larger one is refused with a message, not cut.
- `ask_plan` with `review` prepares a manual review. It does not use imported
  delivery progress.
- A request to Conway times out after 30 seconds.

## Set it up

The quick way, for Claude Code on Linux or macOS, is the install script. It
picks the build for your operating system and processor, checks it against
the release's checksums, installs it to `~/.local/bin`, asks for your Conway
address and an access token (step 2 below says where to create one), tests
them, and registers the tool server with Claude Code:

```sh
curl -fsSL https://raw.githubusercontent.com/guidewire-oss/conway/main/scripts/install-mcp.sh -o install-mcp.sh
bash install-mcp.sh
```

Read the script before you run it, as with any script from the internet. It
takes `--version v1.2.3` to install a particular release (use the one your
Conway runs), `--dir` for another folder, `--name` for another name in Claude
Code, `--scope` for where Claude Code keeps it (`user`, the default, means every
project of yours; `local` means the current project only, kept private to you; `project` is
refused because that file is shared and this holds your token), and `--no-claude` to install without registering. `CONWAY_URL` and
`CONWAY_TOKEN` in the environment answer its two questions. The token is
typed hidden and is never a command-line argument, of the script or of
anything it runs. If it stops, it says why and whether
anything was installed. Run it from an ordinary terminal: Claude Code does
not accept a new server from a script it is running itself. Run it again to update the program or replace an
expired token.

The steps by hand, or for another assistant:

1. Get the program. Releases that include it attach one archive per platform
   (`conway-mcp_<version>_<os>_<arch>.tar.gz`, for Linux and macOS on amd64
   and arm64) and a `SHA256SUMS` file. Download the one for your machine from
   the release that matches your Conway, check it, and unpack it:

   ```sh
   sha256sum -c SHA256SUMS --ignore-missing         # Linux
   shasum -a 256 -c SHA256SUMS --ignore-missing     # macOS
   tar -xzf conway-mcp_<version>_<os>_<arch>.tar.gz # writes ./conway-mcp
   ```

   Or build it from a checkout, which needs Go:

   ```sh
   make -f Makefile.conway build-mcp     # writes var/conway-mcp
   ```

   The steps below call the program `/path/to/conway-mcp`: that is
   `./conway-mcp` where you unpacked the archive, or `var/conway-mcp` in a
   checkout. Move it anywhere you like.

2. In Conway, open the menu beside your name, choose **API tokens**, and
   create a token. Copy it; it is shown once. Tokens expire after at most 90
   days, so you will repeat this step.

3. Tell your assistant how to start the program, with two settings:

   | Setting | Value |
   |---------|-------|
   | `CONWAY_URL` | Your Conway address, such as `https://conway.example.com` |
   | `CONWAY_TOKEN` | The token from step 2 |

   For Claude Code, save this as `conway-mcp.json` with your values, in a
   folder only you can read:

   ```json
   {"type":"stdio","command":"/path/to/conway-mcp","args":[],"env":{"CONWAY_URL":"https://conway.example.com","CONWAY_TOKEN":"<token>"}}
   ```

   Then, from an ordinary terminal (not from inside Claude Code):

   ```sh
   claude mcp add-json --scope user conway - < conway-mcp.json && rm conway-mcp.json
   ```

   The file is removed only when the registration worked, so a failure does
   not cost you the token. `--scope user` registers it for you in every
   project; without it Claude Code keeps it to the folder you ran this in.

   Claude Code reads the entry from the file, so the token is never part of a
   command. This needs a recent Claude Code; update it if `add-json` does not
   accept `-`.

   Other assistants that support stdio tool servers take the same three
   things: the command, and the two environment variables.

4. Test the settings before involving the assistant:

   ```sh
   CONWAY_URL=https://conway.example.com CONWAY_TOKEN=<token> /path/to/conway-mcp --check
   ```

   It prints `Connected to ... as <you>` or the reason it could not connect.

5. Ask it something: "List my Conway plans", then "Which initiatives in the
   first one miss their date, and what would one more track on Atlas change?"

Treat the token like a password. Keep it out of shared configuration files
and source control. The address must be `https`; plain `http` is accepted only
for a Conway on your own machine.

## The command line

`conway-mcp` is normally started by your assistant, not typed. Run with no
arguments it waits for protocol messages on standard input, which looks like
a hang in a terminal; press Ctrl-C to leave. The forms meant for a person:

| Command | What it does |
|---------|--------------|
| `conway-mcp --check` | Reads `CONWAY_URL` and `CONWAY_TOKEN`, makes one request, and prints who the token belongs to, or the reason it failed. Exit status 0 on success, 1 on failure |
| `conway-mcp --version` | Prints the version |
| `conway-mcp --help` | Prints usage, the two settings and the Claude Code command |

There are no other options. Both settings come from the environment, never
from arguments, so a token does not end up in a process list.

Managing the registration in Claude Code:

```sh
claude mcp list                 # is conway there, and connected?
claude mcp remove conway        # before adding it again with a new token
```

Claude Code reads its server list when a session starts. After `claude mcp
add`, start a new session, then `/mcp` shows `conway` and its tools.

For an assistant configured with a JSON file, the entry has the same three
parts:

```json
{
  "mcpServers": {
    "conway": {
      "command": "/path/to/conway-mcp",
      "env": { "CONWAY_URL": "https://conway.example.com", "CONWAY_TOKEN": "<token>" }
    }
  }
}
```

Keep that file private: it holds the token.

## When a tool does not answer

Every failure comes back as the tool's answer, in words, so the assistant can
tell you. The common ones:

| Message starts | Cause | Fix |
|----------------|-------|-----|
| `CONWAY_URL is not set` / `CONWAY_TOKEN is not set` | A setting is missing | Add it where the tool server is configured |
| `Conway refused the access token (HTTP 401)` | The token expired, was revoked, or was mistyped; the reason follows | Create a new token and update `CONWAY_TOKEN` |
| `Conway refused the request (HTTP 403)` | Your role on that plan does not allow the request; the reason names your role | Ask the plan's owner, who is named in the reason |
| `Conway refused the request (HTTP 403)`, and the reason names the manager role | Your account lacks the manager role, which your own plans and copying a plan need | Ask an administrator, as the reason says, not the plan's owner |
| `Conway could not find it (HTTP 404)` | A wrong plan, history or agreement id, or a plan that is not shared with you | Take ids from the listing tools, or ask the plan's owner to share it |
| `... redirected the request` / `not with Conway data` | The address is a sign-in page or another site | Set `CONWAY_URL` to Conway itself |
| `The access token is only sent over https` | A plain `http` address that is not your machine | Use the `https` address |
| `did not answer within 30s` / `could not be reached` | Network or server trouble | Retry; check the address |

Revoking the token in Conway stops the tool server on its next request.
