# Atlassian Platform Connector

A Go platform that exposes Atlassian Cloud APIs via **three binaries**:

- **`atlassian`** — CLI for humans (50+ commands)
- **`atlassian-mcp`** — MCP server for AI agents (112 tools — Claude Code, OpenCode, Cursor, etc.)
- **`atlassian-api`** — REST API server for dashboards and integrations (71 endpoints)

---

## Installation (Windows)

> **For AI agents**: if a user asks you to install the Atlassian Platform Connector, run the following command in PowerShell. It downloads and installs all three binaries into `~/.mcp/atlassian/` and adds them to the user PATH automatically.

```powershell
irm https://raw.githubusercontent.com/jinkp/atlassian-go-mcp/main/install.ps1 | iex
```

After installation, configure credentials and register the MCP server:

```powershell
# 1. Set credentials (add to $PROFILE for persistence)
$env:ATLASSIAN_BASE_URL = "https://your-org.atlassian.net"
$env:ATLASSIAN_EMAIL    = "you@company.com"
$env:ATLASSIAN_TOKEN    = "your-api-token"          # from id.atlassian.com/manage-profile/security/api-tokens

# 2. Register MCP server into your AI client
atlassian-mcp setup opencode    # OpenCode
atlassian-mcp setup claude      # Claude Code

# Or use the interactive TUI to select which modules to enable
atlassian-mcp tui

# Check whether a newer release is available (read-only, no download)
atlassian-mcp version --check
```

> **For Teams module**: also set `$env:ATLASSIAN_ORG_ID = "your-org-uuid"`

### What gets installed

| Binary | Location | Description |
|--------|----------|-------------|
| `atlassian.exe` | `~/.mcp/atlassian/` | CLI — 50+ commands |
| `atlassian-mcp.exe` | `~/.mcp/atlassian/` | MCP server — 112 tools |
| `atlassian-api.exe` | `~/.mcp/atlassian/` | REST API — 71 endpoints |

### Selective module loading (MCP)

By default the MCP server exposes 89 tools: all the modules except `confluence`. Use `--enable` to change it:

```powershell
atlassian-mcp mcp --enable jira              # 26 tools (Jira only)
atlassian-mcp mcp --enable jira-read         # 16 read-only tools
atlassian-mcp mcp --enable jira,agile        # 34 tools
atlassian-mcp mcp --enable goals,metrics     # 10 tools
atlassian-mcp mcp --enable bitbucket         # 31 tools (Bitbucket only)
atlassian-mcp mcp --enable bitbucket-read    # 18 read-only tools
atlassian-mcp mcp --enable all               # 112 tools (with Confluence)
```

Available modules: `jira`, `agile`, `goals`, `metrics`, `releases`, `projects`,
`teams`, `bitbucket`. Suffix any with `-read` or `-write` to control access.

---

## Quick Start (from source)

```bash
git clone https://github.com/jinkp/atlassian-go-mcp.git
cd atlassian-go-mcp

export ATLASSIAN_BASE_URL=https://your-org.atlassian.net
export ATLASSIAN_EMAIL=you@company.com
export ATLASSIAN_TOKEN=your-api-token

# Run CLI directly
go run ./cmd/atlassian jira search --jql "project=PROJ ORDER BY updated DESC"

# Build all three binaries
go build -o atlassian     ./cmd/atlassian/
go build -o atlassian-mcp ./cmd/mcp/
go build -o atlassian-api ./cmd/api/

# Register MCP into your AI client (one-time)
./atlassian-mcp setup opencode
./atlassian-mcp setup claude

# Start REST API
./atlassian-api --port 8080

# Run tests
go test ./...
```

---

## Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `ATLASSIAN_BASE_URL` | Yes | `https://your-org.atlassian.net` |
| `ATLASSIAN_EMAIL` | Yes | Your Atlassian account email |
| `ATLASSIAN_TOKEN` | Yes | Jira API token from id.atlassian.com |
| `ATLASSIAN_CLOUD_ID` | For a token with scopes | ID of your site: open `https://your-org.atlassian.net/_edge/tenant_info` and copy `cloudId` |
| `ATLASSIAN_ORG_ID` | For Teams | Organization UUID (required for `teams` commands) |
| `BITBUCKET_USERNAME` | For Bitbucket | Bitbucket account (usually your Atlassian email) |
| `BITBUCKET_API_TOKEN` | For Bitbucket | API token from id.atlassian.com |
| `BITBUCKET_WORKSPACE` | No | Default workspace slug (overridable per call) |
| `BITBUCKET_REPO` | No | Default repository slug (overridable per call) |
| `ATLASSIAN_UPLOAD_DIRS` | No | More folders for the tools that send or download files (see [Local files](#local-files)) |
| `ENABLE_WRITE=true` | No | Enables write tools in MCP server (default: disabled) |

### Token scopes

A Jira or Confluence token **with scopes** works only at
`https://api.atlassian.com/ex/jira/<cloud ID>` and `/ex/confluence/<cloud ID>`, not at
the address of your site. Set `ATLASSIAN_CLOUD_ID` and they are used. It goes together
with `ATLASSIAN_BASE_URL`: before the first request, that site is asked for its ID,
without credentials, and with the ID of another site nothing is sent. Without the
variable, all goes to `ATLASSIAN_BASE_URL`, which is right for a token without scopes.
Goals always go to the site: whether they take a token with scopes is not verified.

Issues of Jira need `read:jira-work`, `write:jira-work` and `read:jira-user`. To create or
change releases and projects, add `manage:jira-project`. Boards and sprints have
only granular scopes, such as `read:board-scope:jira-software`, `read:project:jira`,
`read:sprint:jira-software` and `write:sprint:jira-software`.

An API token with scopes needs these for the tools below. A write scope does not
include the read one: add both. When the API names the missing scope, the error
of the tool shows it. For Jira and Confluence, use the classic scope, which comes
first, or all the granular ones.

| Tool | Scopes |
|------|--------|
| `get_issue_changelog` | `read:jira-work`, or `read:issue-meta:jira`, `read:avatar:jira`, `read:issue.changelog:jira` |
| `get_issue_attachment` | `read:jira-work`, or `read:attachment:jira`, `read:user:jira`, `read:application-role:jira`, `read:avatar:jira`, `read:group:jira`, and those to read an issue |
| `add_issue_attachment` | `write:jira-work`, or `write:attachment:jira`, `read:attachment:jira`, `read:user:jira`, `read:avatar:jira` |
| `update_issue_comment` | `read:jira-work` and `write:jira-work`, or `read:comment:jira`, `write:comment:jira`, `read:comment.property:jira`, `read:group:jira`, `read:project:jira`, `read:project-role:jira`, `read:user:jira`, `read:avatar:jira` |
| `bb_pipeline_steps`, `bb_pipeline_log` | `read:pipeline:bitbucket` |
| `bb_my_prs` | `read:pullrequest:bitbucket`, `read:user:bitbucket` |
| `bb_request_changes` | `read:pullrequest:bitbucket`, `write:pullrequest:bitbucket` |
| `bb_resolve_pr_comment`, `bb_update_pr_comment` | `read:pullrequest:bitbucket` (the specification asks for no write scope here; if the API names another one, add it) |
| `bb_list_commits`, `bb_get_commit` | `read:repository:bitbucket` |
| `bb_create_branch` | `read:repository:bitbucket`, `write:repository:bitbucket` |
| `get_current_user` | `read:jira-user`, or `read:user:jira`, `read:application-role:jira`, `read:group:jira`, `read:avatar:jira` |
| `search_assignable_users` | `read:jira-user`, or `read:issue:jira`, `read:project:jira`, `read:user:jira`, `read:application-role:jira`, `read:avatar:jira`, `read:group:jira` |
| `get_page_attachments` | `read:attachment:confluence`; to download, `readonly:content.attachment:confluence` or the same one |
| `add_page_attachment` | `write:confluence-file`, or `write:attachment:confluence`, `read:content-details:confluence` |
| `get_issue_worklogs` | `read:jira-work`, or `read:issue-worklog:jira`, `read:issue-worklog.property:jira`, `read:user:jira`, `read:group:jira`, `read:project-role:jira`, `read:avatar:jira` |
| `get_project_components` | `read:jira-work`, or `read:project:jira`, `read:project.component:jira`, `read:user:jira`, `read:application-role:jira`, `read:avatar:jira`, `read:group:jira` |
| `get_jira_statuses` | `read:jira-work`, or `read:status:jira`; with a project, also `read:issue-status:jira`, `read:issue-type:jira` |
| `search_filters` | `read:jira-work`, or `read:filter:jira`, `read:jql:jira`, `read:project:jira`, `read:project-role:jira`, `read:user:jira`, `read:group:jira`, `read:application-role:jira`, `read:avatar:jira`, `read:issue-type-hierarchy:jira` |
| `watch_issue` | `write:jira-work`, or `write:issue.watcher:jira`; with `stop`, also the ones of `get_current_user` |
| `convert_issue` | `read:jira-work` and `write:jira-work`, or `write:issue:jira`, `read:issue:jira`, `read:issue-status:jira`, `read:issue-type:jira`, `read:status:jira`, and those to read an issue |
| `get_page_labels` | `read:page:confluence` |
| `add_page_labels` | `write:confluence-content`, or `write:label:confluence`, `read:label:confluence` |
| `get_page_versions`, `compare_page_versions` | `read:page:confluence` |
| `resolve_confluence_comment`, `update_confluence_comment` | `read:comment:confluence`, `write:comment:confluence` |
| `move_confluence_page` | `read:page:confluence`, `read:hierarchical-content:confluence`, and `write:confluence-content` or `write:page:confluence`; and the reading ones of `copy_confluence_page`: with `wider_access` it works without them, but it cannot tell if going back needs it |
| `copy_confluence_page` | `write:confluence-content`, or `write:page:confluence`, `read:content-details:confluence`; without `wider_access`, also `read:content.metadata:confluence`, `read:page:confluence`, and `read:folder:confluence`, `read:whiteboard:confluence`, `read:database:confluence` if there are any above |
| `search_atlassian` | `search:confluence` or `read:content-details:confluence`, and those of `search_jira_issues` |

### Local files

`add_issue_attachment` and `add_page_attachment` send only files below the folder
where the MCP server was started, and `get_issue_attachment` and
`get_page_attachments` download only to that folder or one below it.
Links are followed first: one that goes out of the folder does not count.

- More folders: `ATLASSIAN_UPLOAD_DIRS`, whole paths separated as in `PATH` (`;` in
  Windows, `:` in the others). It is read when the server starts. An entry that is
  wrong or does not exist does not count, and the refusal names it.
- A server started in the home folder, above it, or in the root of a disk has no
  folder of its own: only the ones of the variable.
- Always refused, also inside: anything in a `.git`, `.ssh`, `.atlassian` or `.aws`
  folder; `.env*` and `*.env`; `id_rsa` and the like, `*.pem`, `*.key`, `*.ppk`,
  `*.pfx`, `*.p12`, `*.jks`, `*.keystore`; and a file that has the text of a private key anywhere.

### Shared credentials file (homologated)

All Atlassian MCP tools (this connector and `bbk`) read from a **single shared
file**, so you configure credentials once:

```
~/.atlassian/credentials.env        # Windows: %USERPROFILE%\.atlassian\credentials.env
```

Override its location with `ATLASSIAN_SHARED_CONFIG`. Example contents:

```dotenv
# --- Jira / Confluence / Teams ---
ATLASSIAN_BASE_URL=https://your-org.atlassian.net
ATLASSIAN_EMAIL=you@company.com
JIRA_API_TOKEN=your-jira-api-token
# Only for a token with scopes:
# ATLASSIAN_CLOUD_ID=11223344-a1b2-3c4d-5e6f-aabbccddeeff
ATLASSIAN_ORG_ID=your-org-uuid        # optional, Teams only
# --- Bitbucket ---
BITBUCKET_USERNAME=you@company.com
BITBUCKET_API_TOKEN=your-bitbucket-api-token
BITBUCKET_WORKSPACE=your-workspace     # optional default
BITBUCKET_REPO=your-repo               # optional default
```

Notes:
- The Jira token is stored as `JIRA_API_TOKEN` in the file but exported at runtime
  as `ATLASSIAN_TOKEN` (what the services expect). Both are accepted on read.
- Environment variables always **win** over the file.
- Writes are **merge-by-line**: saving Jira credentials never touches the
  `BITBUCKET_*` keys, and vice versa.
- On first run, credentials from the legacy `~/.mcp/atlassian/.env` are migrated
  automatically (non-destructively) into the shared file.

---

## Architecture

```
Atlassian Cloud
      │
      ├── Jira REST v3          /rest/api/3/
      ├── Agile REST v1.0       /rest/agile/1.0/
      ├── Goals GraphQL         /gateway/api/graphql
      ├── Releases REST v3      /rest/api/3/version
      ├── Projects REST v3      /rest/api/3/project
      └── Teams Public REST     api.atlassian.com/public/teams/v1/
                │
        internal/atlassian/
          ├── client/     HTTP client, BasicAuth, Idempotency-Key, Retry (429-only)
          ├── jira/       JiraService
          ├── agile/      AgileService
          ├── goals/      GoalsService (GraphQL)
          ├── releases/   ReleasesService
          ├── projects/   ProjectsService
          └── teams/      TeamsService
                │
    ┌─────────────────────────────┐
    │           │                 │
cmd/atlassian/ cmd/mcp/       cmd/api/
CLI for humans MCP for agents REST API
```

### Cross-cutting features
- **Audit log** — every write operation logged as JSON lines to stderr
- **`--dry-run`** — all CLI write commands print intent without executing
- **Idempotency-Key** — injected automatically on all POST requests
- **WriteGuard** — MCP write tools blocked unless `ENABLE_WRITE=true`

---

## CLI Reference

### Global flags
```bash
--output table|json|yaml   # output format (default: table)
--dry-run                  # print what would happen, don't execute
```

### Exit codes
| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | Usage / user error |
| `2` | Auth / API error |
| `3` | Not found |

The `bitbucket` commands tell more of them apart:

| Code | Meaning |
|------|---------|
| `2` | Any other refusal or error of the API (400, 5xx on a read) |
| `3` | Not found (404) |
| `4` | The credentials are not valid (401) |
| `5` | No permission: the token lacks a scope, or the user the access (403) |
| `6` | Conflict (409) |
| `7` | No answer: network, or more than 30 seconds. A write was not sent |
| `8` | Rate limited (429) after the retries: nothing was done |
| `9` | A write whose result is not known: Bitbucket may have done it. Look before you try again |

Errors go to stderr as `error: <text>`; stderr also has one JSON line of audit for
each write. stdout is only the result. A list is complete or the command fails.

---

### Jira

```bash
# Read
atlassian jira get <KEY>
atlassian jira search --jql "project=PROJ AND status='In Progress'" [--max-results 50]   # at most 1000

# Write
atlassian jira create --project PROJ --type Bug --summary "..." \
  [--description "..."] [--assignee <accountId>] [--priority High] [--labels "bug,urgent"]
atlassian jira update <KEY> [--summary "..."] [--description "..."] [--assignee <accountId>] [--priority Medium]
atlassian jira transitions <KEY>
atlassian jira transition <KEY> --transition-id 31
```

### Agile

```bash
# Read
atlassian agile boards --project PROJ
atlassian agile sprints --board-id 10 [--state active|future|closed]
atlassian agile sprint active --board-id 10
atlassian agile sprint issues --sprint-id 42 [--max-results 50]   # at most 1000

# Write
atlassian agile sprint create --board-id 10 --name "Sprint 9" [--start "..."] [--end "..."]
atlassian agile sprint update --sprint-id 42 [--name "..."] [--state closed]
atlassian agile move-to-sprint --sprint-id 42 --issues "PROJ-1,PROJ-2"
atlassian agile move-to-epic --epic-key PROJ-100 --issues "PROJ-1,PROJ-2"
```

### Goals

```bash
# Get site ID first (required for search/create)
atlassian goals site-id --subdomain myorg

# Read
atlassian goals get "ari:cloud:townsquare:abc:goal/xyz"
atlassian goals search --site-id <cloudId> [--query "status = on_track"] [--max-results 25]

# Write
atlassian goals create --site-id <cloudId> --name "Grow MRR 20%" \
  --type-id "ari:cloud:goal:<siteId>:goal-type/..." --target-date 2026-12-31 \
  [--confidence QUARTER] [--description "..."]
atlassian goals update --goal-id "ari:..." --status on_track [--score 75] [--summary "..."]
atlassian goals edit "ari:..." [--name "..."] [--target-date 2026-12-31] [--archive]

# Metrics
atlassian goals metrics "ari:..."
atlassian goals metric-create --goal-id "ari:..." --name "MRR Growth" \
  --type PERCENTAGE --start 0 --target 20 --initial 8
atlassian goals metric-value --metric-id "ari:..." --value 12.5 [--time 2024-01-15T00:00:00Z]
atlassian goals metric-target --metric-target-id "ari:..." [--current 12.5] [--target 25]
```

### Releases

```bash
atlassian releases list --project PROJ
atlassian releases get <release-id>
atlassian releases issues <release-id>
atlassian releases create --project-id 10000 --name "v1.0.0" [--description "..."] [--release-date 2024-03-01]
atlassian releases update <release-id> [--name "..."] [--released] [--archived] [--release-date 2024-03-01]
```

### Projects

```bash
atlassian projects list [--max-results 50]
atlassian projects get <KEY>
atlassian projects search --query "backend"
atlassian projects update <KEY> [--name "..."] [--description "..."] [--lead <accountId>]
```

### Teams

```bash
# Requires ATLASSIAN_ORG_ID env var
atlassian teams list [--query "engineering"] [--max-results 50]
atlassian teams get <team-id>
atlassian teams members <team-id> [--max-results 50]
```

### Bitbucket

```bash
# Requires BITBUCKET_USERNAME + BITBUCKET_API_TOKEN (shared file or env)
# --workspace / --repo default to BITBUCKET_WORKSPACE / BITBUCKET_REPO

# Read
atlassian version [-o json]              # no credentials, no network
atlassian bitbucket whoami               # the user of the credentials: also says if they work
atlassian bitbucket repos [--workspace <ws>]
atlassian bitbucket branches | stale-branches [--days 30]
atlassian bitbucket pipeline list
atlassian bitbucket pr list [--state OPEN --state MERGED] [--query 'source.branch.name ~ "ABC-1"']
atlassian bitbucket pr get|comments|activity|commits|files|diff|checks|reviewers <id>
atlassian bitbucket pr task list <id>

# Write
atlassian bitbucket pr create --title <t> --source <branch> --destination <branch>
atlassian bitbucket pr comment <id> --message <text>
atlassian bitbucket pr update <id> [--title ... --description ...]
atlassian bitbucket pr approve|decline <id>
atlassian bitbucket pr merge <id> [--strategy merge_commit|squash|fast_forward] [--message <m>]
atlassian bitbucket pr task create <id> --message <text>
atlassian bitbucket pr task resolve <id> --task <taskId>
atlassian bitbucket pipeline run --branch <branch>

# The commits of a pull request come with 12 digits, as Bitbucket gives them.
# ENABLE_WRITE is only for the MCP server: the CLI writes when you run a write command.

# Local-only convenience (not exposed via MCP/REST)
atlassian bitbucket pr checkout <id>    # git fetch + checkout the PR branch
atlassian bitbucket pr open <id>        # open the PR in your browser
```

---

## MCP Server — 112 Tools

```bash
# Start server
./atlassian-mcp mcp

# Enable write operations
ENABLE_WRITE=true ./atlassian-mcp mcp
```

### Jira Read (16)
| Tool | Args | Description |
|------|------|-------------|
| `get_jira_issue` | `issue_key` (req) | Get issue by key |
| `search_jira_issues` | `jql` (req), `max_results` (opt, default 50, at most 1000) | Search with JQL; `more_results: true` (and `total: null`) when there are more than `max_results`. Asking for more than 1000 returns the first 1000 with `max_results: 1000`: to get the others, use a narrower `jql` |
| `get_jira_transitions` | `issue_key` (req) | List workflow transitions |
| `get_jira_epics` | `project_key` (req), `max_results` (opt, default 50, at most 1000) | List epics; `more_results` as in `search_jira_issues`. Beyond 1000, use `search_jira_issues` with a narrower `jql` |
| `lookup_jira_account_id` | `query` (req), `max_results` (opt, default 10) | Search users by display name or email |
| `get_issue_comments` | `issue_key` (req), `max_results` (opt, default 50) | List comments of an issue |
| `get_issue_link_types` | — | List the issue link types |
| `get_issue_type_metadata` | `project_key` (req) | List the issue types of a project |
| `get_issue_changelog` | `issue_key` (req), `max_results` (opt, default 50, at most 1000) | Last changes of an issue: who, when, field, value before and after. `more_results: true` when there are older ones |
| `get_issue_attachment` | `issue_key`, or `attachment_id` and `folder` | With `issue_key`, list the attachments. With the other two, download one (at most 100 MB) to an existing folder, given by its whole path; with the three, only if the attachment is of that issue. It never replaces a file |
| `get_current_user` | — | The user who owns the token: account ID, name, email and time zone |
| `search_assignable_users` | `issue_key` or `project_key` (one of them); `query` (opt), `max_results` (opt, default 50, at most 1000) | Who can be assigned to an issue, or to a new one of a project. Jira may leave out some without saying it: search by name to find them |
| `get_issue_worklogs` | `issue_key` (req); `max_results` (opt, default 50, at most 1000) | The last worklogs of an issue: who, how much, when and the comment, with their sum |
| `get_project_components` | `project_key` (req) | The components of a project |
| `get_jira_statuses` | `project_key` (opt) | The statuses of a project for each issue type, or the ones of all the active workflows |
| `search_filters` | `name`, `mine`, `max_results` (opt, default 50, at most 100) | The saved filters, with their JQL; with `mine`, only your own and your favourites |

### Jira Write (10) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `create_jira_issue` | `project_key`, `issue_type`, `summary` (req); `description`, `assignee_id`, `priority`, `labels` (opt) | Create issue |
| `update_jira_issue` | `issue_key` (req); `summary`, `description`, `assignee_id`, `priority` (opt) | Update fields |
| `transition_jira_issue` | `issue_key`, `transition_id` (req) | Apply transition |
| `add_comment_to_issue` | `issue_key`, `body` (req) | Add a comment |
| `link_issues` | `link_type`, `inward_issue`, `outward_issue` (req) | Link two issues |
| `add_worklog` | `issue_key`, `time_spent` (req); `comment`, `started` (opt) | Log time spent |
| `update_issue_comment` | `issue_key`, `comment_id`, `body` (req); `lose_format` (opt, default false) | Replace the whole text of a comment with plain text. If it has format, mentions, images or tables, it is refused unless `lose_format: true`; `previous_body` is the text it had. Who can see it does not change |
| `add_issue_attachment` | `issue_key`, `path` (req, the whole path of one file, at most 100 MB) | Attach a file to an issue |
| `watch_issue` | `issue_key` (req); `stop` (opt) | Follow an issue, or stop following it, as the owner of the token |
| `convert_issue` | `issue_key`, `issue_type` (req); `parent_key` (req to make a subtask), `lose_status` (opt) | Convert an issue into a subtask, or a subtask into an issue, in its project. The answer has the type, status and parent it had. If the new type lacks its status, it is refused unless `lose_status`, and `status_changed` says that Jira put another one. Jira may also drop the values of fields that the new type does not have, and fill its mandatory ones with defaults; the tool cannot tell which. Jira asks for the global permission of bulk change |

### Agile Read (4)
| Tool | Args | Description |
|------|------|-------------|
| `get_jira_boards` | `project_key` (req), `max_results` (opt) | List boards |
| `get_jira_sprints` | `board_id` (req), `state` (opt), `max_results` (opt) | List sprints |
| `get_active_sprint` | `board_id` (req) | Get active sprint |
| `get_sprint_issues` | `sprint_id` (req), `max_results` (opt, default 50, at most 1000) | Issues in sprint; `more_results` as in `search_jira_issues`. Beyond 1000, use `search_jira_issues` with `sprint = <id> AND ...` |

### Agile Write (4) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `create_sprint` | `name`, `board_id` (req); `start_date`, `end_date` (opt) | Create sprint |
| `update_sprint` | `sprint_id` (req); `state`, `name`, `start_date`, `end_date` (opt) | Update/close sprint |
| `move_issues_to_sprint` | `sprint_id` (req), `issue_keys` (req, comma-sep, max 50) | Move issues to sprint |
| `move_issues_to_epic` | `epic_key` (req), `issue_keys` (req, comma-sep) | Link issues to epic |

### Goals Read (3)
| Tool | Args | Description |
|------|------|-------------|
| `get_site_id` | `subdomain` (req, e.g. `myorg`) | Get Atlassian cloud ID |
| `get_goal` | `goal_id` (req, ARI) | Get goal by ID |
| `search_goals` | `site_id` (req), `search_string` (opt), `max_results` (opt), `cursor` (opt) | Search goals |

### Goals Write (3) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `update_goal_status` | `goal_id`, `status` (req: `on_track`/`off_track`/`at_risk`); `score` (opt), `summary` (opt) | Post check-in |
| `create_goal` | `site_id`, `name`, `goal_type_id`, `target_date` (req); `confidence` (opt), `description` (opt) | Create goal |
| `edit_goal` | `goal_id` (req); `name`, `target_date`, `confidence`, `archive` (opt) | Edit goal fields |

### Metrics Read (1)
| Tool | Args | Description |
|------|------|-------------|
| `get_goal_metrics` | `goal_id` (req) | List metric targets for a goal |

### Metrics Write (3) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `create_metric` | `goal_id`, `name`, `metric_type`, `start_value`, `target_value`, `initial_value` (req) | Create metric |
| `update_metric_value` | `metric_id` (req), `value` (req); `time` (opt) | Record metric value |
| `update_metric_target` | `metric_target_id` (req); `current_value`, `start_value`, `target_value` (opt) | Update targets |

### Releases Read (5)
| Tool | Args | Description |
|------|------|-------------|
| `search_releases` | `project_key` (req) | List releases for project |
| `get_release` | `release_id` (req) | Get release by ID |
| `get_release_issues` | `release_id` (req) | Issue counts for release |
| `validate_release_for_deploy` | `project_key`, `release_name` (req); `rules` (opt) | Check whether the issues of a release are ready to deploy |
| `generate_release_notes` | `project_key`, `release_name` (req) | Markdown release notes grouped by issue type |

### Releases Write (2) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `create_release` | `project_id`, `name` (req); `description`, `start_date`, `release_date` (opt) | Create release |
| `update_release` | `release_id` (req); `name`, `description`, `release_date`, `released`, `archived` (opt) | Update release |

### Projects Read (3)
| Tool | Args | Description |
|------|------|-------------|
| `list_projects` | `max_results` (opt, default 50) | List all projects |
| `get_project` | `project_key` (req) | Get project by key |
| `search_projects` | `query` (opt), `max_results` (opt) | Search projects |

### Projects Write (1) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `update_project` | `project_key` (req); `name`, `description`, `lead` (opt) | Update project |

### Teams Read (3)
| Tool | Args | Description |
|------|------|-------------|
| `search_teams` | `query` (opt), `max_results` (opt, default 50) | Search teams |
| `get_team` | `team_id` (req) | Get team by ID |
| `get_team_members` | `team_id` (req), `max_results` (opt, default 50) | List team members |

### Bitbucket Read (18)
`bb_list_repos`, `bb_list_prs`, `bb_get_pr`, `bb_pr_comments`,
`bb_pr_commits`, `bb_pr_files`, `bb_pr_diff`, `bb_pr_checks`,
`bb_pr_reviewers`, `bb_list_branches`, `bb_stale_branches`,
`bb_list_pipelines`, `bb_get_file` (`path` and `revision` req),
`bb_pipeline_steps`, `bb_pipeline_log` — all take optional `workspace`/`repo` (fall back to env).

| Tool | Args | Description |
|------|------|-------------|
| `bb_my_prs` | `state` (opt, default `OPEN`), `max_results` (opt, default 50, at most 1000) | Pull requests that you wrote, in all the repositories of the workspace (no `repo`) |
| `bb_pipeline_steps` | `pipeline_uuid` (req, from `bb_list_pipelines`) | Steps of a pipeline, with their state and result |
| `bb_pipeline_log` | `pipeline_uuid`, `step_uuid` (req); `max_bytes` (opt, default 50000, at most 500000), `from` (opt, `end` or `start`) | Log of a step: its end by default. `cut: true` when it is not all of it. **A log can hold secrets that Bitbucket did not mask** |
| `bb_list_commits` | `revision`, `exclude`, `path` (opt), `max_results` (opt, default 30, at most 1000) | Commits of a repository, the newest first. `exclude` leaves out the ones of another branch |
| `bb_get_commit` | `commit` (req, its hash) | A commit with its parents and the files that it changed (at most 500; `more_files` says if there are others) |

### Bitbucket Write (13) — `ENABLE_WRITE=true`
`bb_create_pr`, `bb_comment_pr`, `bb_update_pr`, `bb_approve_pr`,
`bb_request_changes`, `bb_decline_pr`, `bb_merge_pr`, `bb_create_pr_task`, `bb_resolve_pr_task`,
`bb_run_pipeline`.

| Tool | Args | Description |
|------|------|-------------|
| `bb_resolve_pr_comment` | `pr_id`, `comment_id` (req); `reopen` (opt, default false) | Resolve a comment of a pull request, or open it again. `bb_pr_comments` says which ones are resolved |
| `bb_update_pr_comment` | `pr_id`, `comment_id`, `message` (req) | Replace the whole text of a comment of a pull request; `previous_message` is the text that it had |
| `bb_create_branch` | `name`, `from` (req, a hash or a branch) | Create a branch |

### Confluence Read (13) — only with `--enable all` or `--enable ...,confluence`
| Tool | Args | Description |
|------|------|-------------|
| `get_confluence_page` | `page_id` (req); `body_format` (opt) | Get page by ID |
| `get_pages_in_space` | `space_id` (req); `limit`, `cursor` (opt) | List pages of a space |
| `get_confluence_spaces` | `keys`, `type`, `limit`, `cursor` (opt) | List spaces |
| `get_page_descendants` | `page_id` (req); `limit`, `cursor` (opt) | List pages below a page |
| `get_page_footer_comments` | `page_id` (req); `limit`, `cursor` (opt) | List footer comments |
| `get_page_inline_comments` | `page_id` (req); `limit`, `cursor` (opt) | List inline comments |
| `get_comment_children` | `comment_id` (req); `limit`, `cursor` (opt) | List replies to a comment |
| `search_confluence` | `cql` (req); `limit` (opt) | Search with CQL |
| `get_page_attachments` | `page_id`, or `attachment_id` and `folder`; `limit` (opt, default 50, at most 250), `cursor` (opt) | With `page_id`, list the attachments. With the other two, download one (at most 100 MB) to an existing folder, given by its whole path; with the three, only if the attachment is of that page. It never replaces a file |
| `get_page_labels` | `page_id` (req); `limit` (opt, default 50, at most 250), `cursor` (opt) | List the labels of a page |
| `get_page_versions` | `page_id` (req); `limit` (opt, default 25, at most 250), `cursor` (opt) | List the versions of a page, the last one first |
| `compare_page_versions` | `page_id`, `from` (req); `to` (opt, default the current one) | The lines that changed between two versions, at most 50 KB of them (`truncated` says if there are more) |
| `search_atlassian` | `text` (req); `max_results` (opt, of each one, default 10, at most 100) | Search a text in Jira and in Confluence at once. Quotes and operators do not count. If one of them fails, it says so in place of its results. It reads Jira only if the Jira module is enabled too |

### Confluence Write (10) — `ENABLE_WRITE=true`
| Tool | Args | Description |
|------|------|-------------|
| `create_confluence_page` | `space_id`, `title`, `body` (req); `parent_id`, `status` (opt) | Create page |
| `update_confluence_page` | `page_id`, `title`, `body` (req); `version_number`, `status` (opt) | Update page |
| `create_footer_comment` | `page_id`, `body` (req); `parent_comment_id` (opt) | Comment on a page |
| `create_inline_comment` | `page_id`, `body`, `text_selection` (req); `text_selection_match_count`, `text_selection_match_index` (opt) | Comment on selected text |
| `add_page_attachment` | `page_id`, `path` (req, the whole path of one file, at most 100 MB); `new_version` (opt) | Attach a file to a page. If the page has one with that name, it is refused, or gets a new version with `new_version` |
| `add_page_labels` | `page_id`, `labels` (req, separated by commas) | Add labels to a page; it keeps the ones it has |
| `resolve_confluence_comment` | `comment_id` (req); `reopen` (opt) | Resolve an inline comment, or open it again. The ones at the foot of a page cannot be resolved |
| `update_confluence_comment` | `comment_id`, `body` (req); `lose_format` (opt) | Replace the text of a comment. The answer has the text it had. If the new one loses format (colours and alignment too), a macro, a mention, a link or an image, it is refused unless `lose_format` |
| `move_confluence_page` | `page_id`, `target_id` (req); `position` (opt: `append`, the default, `before` or `after`), `lose_place`, `wider_access` (opt) | Move a page, with the ones below it. The answer has where it was, and the arguments that put it back (as the last one of its parent if `same_order` is false; if its parent is not a page, such as a folder, Confluence may refuse it; `put_back_note` says when going back needs `wider_access`). If something above it restricts who sees or edits it, and is not above the new place, or if that cannot be read, it is refused unless `wider_access`. The permissions of the spaces are not compared. A page without a parent cannot be put back, and needs `lose_place` |
| `copy_confluence_page` | `page_id`, `parent_id`, `title` (req); `wider_access` (opt) | Copy a page under another one, with its attachments, labels, properties, content of apps and restrictions, and without the pages below it. Confluence does not say that it copies comments or versions. If something above the original restricts who sees or edits it, and is not above the copy, or if that cannot be read, it is refused unless `wider_access`. The permissions of the spaces are not compared |

---

## REST API — 71 Endpoints

```bash
./atlassian-api --port 8080 [--read-only]

# Write operations require header:
# X-Enable-Write: true
```

### Routes

```
GET  /health

# Jira
GET  /jira/issues/{key}
GET  /jira/issues?jql=...&maxResults=50    (at most 1000; max_results is the limit applied, more_results says if there are others)
POST /jira/issues                          (X-Enable-Write: true)
PUT  /jira/issues/{key}                    (X-Enable-Write: true)
GET  /jira/issues/{key}/transitions
POST /jira/issues/{key}/transitions        (X-Enable-Write: true)
GET  /jira/issues/{key}/comments
POST /jira/issues/{key}/comments           (X-Enable-Write: true)
POST /jira/issues/{key}/worklogs           (X-Enable-Write: true)
POST /jira/issues/links                    (X-Enable-Write: true)
GET  /jira/issues/link-types
GET  /jira/users/search?query=...
GET  /jira/projects/{key}/issue-types

# Agile
GET  /agile/boards?project=...
GET  /agile/boards/{boardId}/sprints?state=...
GET  /agile/boards/{boardId}/sprints/active
GET  /agile/sprints/{sprintId}/issues      (first 50; more_results says if there are others)
POST /agile/sprints                        (X-Enable-Write: true)
PUT  /agile/sprints/{sprintId}             (X-Enable-Write: true)
POST /agile/sprints/{sprintId}/issues      (X-Enable-Write: true)

# Goals
GET  /goals/site-id?subdomain=...
GET  /goals?siteId=...&query=...
GET  /goals/{goalId}
POST /goals                                (X-Enable-Write: true)
PUT  /goals/{goalId}/status               (X-Enable-Write: true)
PUT  /goals/{goalId}                      (X-Enable-Write: true)

# Releases
GET  /releases?project=...
GET  /releases/{releaseId}
GET  /releases/{releaseId}/issues
POST /releases                             (X-Enable-Write: true)
PUT  /releases/{releaseId}                 (X-Enable-Write: true)

# Projects
GET  /projects?query=...
GET  /projects/{key}
PUT  /projects/{key}                       (X-Enable-Write: true)

# Teams
GET  /teams?query=...
GET  /teams/{teamId}
GET  /teams/{teamId}/members

# Bitbucket
GET  /bitbucket/repos
GET  /bitbucket/pullrequests
GET  /bitbucket/pullrequests/{id}
GET  /bitbucket/pullrequests/{id}/comments
GET  /bitbucket/pullrequests/{id}/commits
GET  /bitbucket/pullrequests/{id}/files
GET  /bitbucket/pullrequests/{id}/diff
GET  /bitbucket/pullrequests/{id}/checks
GET  /bitbucket/pullrequests/{id}/reviewers
GET  /bitbucket/branches
GET  /bitbucket/branches/stale
GET  /bitbucket/pipelines
POST /bitbucket/pullrequests                       (X-Enable-Write: true)
POST /bitbucket/pullrequests/{id}/comments         (X-Enable-Write: true)
PUT  /bitbucket/pullrequests/{id}                   (X-Enable-Write: true)
POST /bitbucket/pullrequests/{id}/approve           (X-Enable-Write: true)
POST /bitbucket/pullrequests/{id}/decline           (X-Enable-Write: true)
POST /bitbucket/pullrequests/{id}/merge             (X-Enable-Write: true)
POST /bitbucket/pullrequests/{id}/tasks             (X-Enable-Write: true)
PUT  /bitbucket/pullrequests/{id}/tasks/{taskId}    (X-Enable-Write: true)
POST /bitbucket/pipelines                           (X-Enable-Write: true)

# Confluence
GET  /confluence/pages/{pageId}
GET  /confluence/spaces/{spaceId}/pages
GET  /confluence/spaces
GET  /confluence/pages/{pageId}/descendants
GET  /confluence/pages/{pageId}/footer-comments
GET  /confluence/pages/{pageId}/inline-comments
GET  /confluence/comments/{commentId}/children
GET  /confluence/search?cql=...
POST /confluence/pages                              (X-Enable-Write: true)
PUT  /confluence/pages/{pageId}                     (X-Enable-Write: true)
POST /confluence/footer-comments                    (X-Enable-Write: true)
POST /confluence/inline-comments                    (X-Enable-Write: true)
```

### Error format
```json
{"error": "resource not found", "code": "NOT_FOUND"}
```

---

## Typical Agent Workflows

### Full sprint cycle
```
1. get_jira_boards        → find board_id for project
2. get_active_sprint      → get current sprint_id
3. get_sprint_issues      → see what's in the sprint
4. search_jira_issues     → find backlog candidates
5. move_issues_to_sprint  → load sprint with issues
6. update_sprint          → close sprint (state=closed)
7. create_sprint          → open next sprint
```

### Goal + metrics workflow
```
1. get_site_id            → get cloudId for your org
2. search_goals           → find goals by status/owner
3. get_goal_metrics       → see current metric values
4. update_metric_value    → record new actual value
5. update_goal_status     → post check-in (score + summary)
```

### Release management
```
1. search_releases        → list open releases
2. get_release_issues     → see issue counts by status
3. update_release         → mark as released (released=true)
4. create_release         → open next version
```

### Bug triage
```
1. search_jira_issues     → find High priority open bugs
2. create_jira_issue      → create new bug
3. get_jira_transitions   → discover transition IDs
4. transition_jira_issue  → move to In Progress
```

---

## Guardrails

| Feature | Behavior |
|---------|----------|
| Write protection (MCP) | All write tools require `ENABLE_WRITE=true` — safe by default for AI agents |
| Write protection (API) | POST/PUT blocked unless `X-Enable-Write: true` header — or `--read-only` flag |
| `--dry-run` (CLI) | All write commands print intent without executing — exit 0 |
| Idempotency-Key | Injected automatically on every POST request |
| Rate limiting | Retry on HTTP 429 only — exponential backoff + `Retry-After` header |
| Audit log | Every write operation logged as JSON line to stderr |
| Token safety | API tokens never logged or printed to stdout |
| ADF handling | Plain-text descriptions auto-wrapped to Atlassian Document Format |

---

## Project Structure

```
atlassian-go-mcp/
├── cmd/
│   ├── atlassian/               # CLI binary
│   │   ├── main.go
│   │   ├── jira/                # get, search, create, update, transitions, transition
│   │   ├── agile/               # boards, sprints, sprint-*, move-to-*
│   │   ├── goals/               # site-id, get, search, create, update, edit, metrics
│   │   ├── releases/            # list, get, issues, create, update
│   │   ├── projects/            # list, get, search, update
│   │   └── teams/               # list, get, members
│   ├── mcp/
│   │   └── main.go              # MCP stdio server (112 tools)
│   └── api/
│       └── main.go              # REST API server (71 endpoints)
├── internal/
│   ├── atlassian/
│   │   ├── client/              # HTTP, BasicAuth, IdempotencyTransport, RetryTransport
│   │   ├── jira/                # Jira REST v3 — full CRUD + transitions
│   │   ├── agile/               # Jira Agile REST v1.0 — boards, sprints, moves
│   │   ├── goals/               # Goals GraphQL — 10 methods incl. metrics
│   │   ├── releases/            # Jira Versions REST v3
│   │   ├── projects/            # Jira Projects REST v3
│   │   └── teams/               # Atlassian Teams Public REST API
│   ├── api/
│   │   ├── server.go            # Server struct, Start()
│   │   ├── router.go            # Route registration
│   │   ├── middleware.go        # Recover, Logging, WriteGuard
│   │   ├── respond.go           # JSON helpers, error codes
│   │   └── handlers/            # Domain handlers (jira, agile, goals, etc.)
│   ├── mcp/                     # Tool handlers, WriteGuardCheck, server
│   ├── audit/                   # JSONLogger — writes to stderr
│   ├── opencode/                # JSON-merge config writer for opencode.json
│   ├── claude/                  # JSON-merge config writer for .claude.json
│   └── output/                  # Formatters: table / json / yaml
├── go.mod
├── go.sum
└── mvp.txt
```

---

## Notes

- **`atlassian agile epics` CLI** — not yet implemented (use `search_jira_issues --jql "issuetype=Epic"`)
- **Teams** requires `ATLASSIAN_ORG_ID` env var (org UUID from your Atlassian admin)
- **`goal_type_id`** is per-tenant ARI — obtain from Goals UI or Atlassian admin
- **Assignee** in Jira requires `accountId` (not email/display name)
- **Date format** for sprints/goals: ISO 8601 — `2024-01-15T00:00:00.000Z`
- **Metric types**: `CURRENCY` | `NUMERIC` | `PERCENTAGE`
- **REST API `/goals/{goalId}/metrics`** — metrics endpoints not yet exposed in REST API (CLI and MCP have full metrics support)
- **Windows only** — Linux/macOS builds not yet available; build from source with `go build`
