# Activity Service

The core domain: activity groups, sessions, invites, attendance/RSVP, and recurring session templates. Everything else in this system (identity, profiles, notifications) exists to support this.

## Running it

Two entry points, both part of `docker compose up`:
- **`cmd/api`** (container `activity`, port `8084`) — long-running HTTP server.
- **`cmd/cron`** (container `activity-cron`) — one-shot batch job, no server, no `restart` policy. Triggered on demand: `docker compose run --rm activity-cron`.

Every route requires a bearer token at the gateway (`^/activity/api/v1/.*` → `RequireAuth: true`, no public carve-outs, no method restrictions) — including the `discover` endpoints.

## When a session has ended

One rule, used by discover, the sessions list and the expiry job: a session ends at its `end_time`, or, when it has none, 3 hours after `start_time` (`domain.DefaultSessionDuration`; the SQL twin is `persistence.sessionEndExpr` - change both together). A session that has started but not ended is still *upcoming*.

`GET /sessions` takes `when`: `upcoming` (the default - not ended yet, soonest first), `past` (ended, **most recent first**, for a history view) or `all` (no time restriction, soonest first; the old behaviour). Anything else is `422 invalid_session_timeframe`. `start_time_from`/`start_time_to` still apply on top. Canceled sessions are not special-cased: they follow the same time rule.

`GET /sessions/discover` lists only scheduled, public sessions that have not ended. The expiry job runs in every API instance: each session is reloaded under its advisory lock first, so only one instance completes it and its event is published once.

## The cron job

Runs 3 steps in order, each independent (a later step still runs if the current one logs an error, per the code, but a hard failure in step N aborts the job):

1. **`GenerateSessionsFromTemplates`** — 14-day lookahead window (hardcoded). For every active template whose `generated_up_to` watermark is behind that window, walks `RecurrenceRule.NextOccurrenceAfter` forward creating one `Session` per occurrence, then advances the watermark.
2. **`ExpireStaleInvites`** — flips every pending `GroupInvite` past `expires_at` to `expired`, publishes `activity.invite.expired`.
3. **`ExpireCompletedSessions`** — flips every scheduled/started `Session` that has ended (see [When a session has ended](#when-a-session-has-ended)) to `completed` (distinct from user-initiated `Complete()`), publishes `activity.session.expired`. The API service also runs it by itself every `ACTIVITY_SESSION_EXPIRY_INTERVAL` (default `5m`, `0` turns it off), so past sessions no longer depend on this cron being run; the cron still does it as well, and still owns the two invite expiries.

Nothing else in the system ever performs these three transitions — without this cron running periodically, stale invites and past-due sessions accumulate forever and keep polluting list/discover queries.

## API

Routes, grouped by resource (all under `/api/v1`):

**Activity groups**: `POST /activity-groups`, `GET /activity-groups/discover`, `GET /activity-groups`, `GET /activity-groups/{id}`, `PUT /activity-groups/{id}`, `POST /activity-groups/{id}/activate`, `DELETE /activity-groups/{id}`.

**Group capacity** (`member_capacity` on the wire, 1-1000, optional = no limit; the domain and the database column still call it `default_capacity`, and it used to be `default_capacity` in the API too: a request that still sends the old name is a `400`, unknown field) is the **member limit**: a join request and its approval each count the confirmed members under the group's capacity lock and answer `409 activity_group_full` at the limit. It is set at creation and changed in the group's `PUT`, which **replaces the whole group as sent**, like the create: send the current `member_capacity` with every save to keep it, and leave it out (or `null`) to remove the limit. A client that does not know the field therefore clears it, which is why the app's edit form must always send it. Rules: creator only (`403 unauthorized`, like every not-allowed action of this service), not on a cancelled or deleted group, 1-1000 (`400` otherwise), and **never below the confirmed members**: `409 capacity_below_members` (equal to the member count is fine), and a refused save changes nothing, the other fields included. The save takes the group's capacity lock before it counts the members, so a join approved at the same moment is counted. It raises the one `activity.updated` event of the save. Sessions work the same way: `PUT /sessions/{id}` replaces `capacity` as sent (missing = unlimited), but lowering it below the confirmed attendees is allowed (it only stops new confirmations).

**Session templates**: `POST/GET /activity-groups/{groupId}/templates`, `GET/PUT/DELETE /templates/{id}`, `POST /templates/{id}/activate`, `POST /templates/{id}/deactivate`.

**Sessions**: `POST /sessions`, `GET /sessions`, `GET /sessions/discover`, `GET /sessions/{id}`, `PUT /sessions/{id}`, `POST /sessions/{id}/start`, `POST /sessions/{id}/complete`, `DELETE /sessions/{id}` (cancel), `PATCH /sessions/{id}/visibility`.

**Members**: `POST /activity-groups/{groupId}/members` (invite), `POST /activity-groups/{groupId}/join-requests`, `GET /activity-groups/{groupId}/members`, `GET .../members/{userId}`, `POST .../members/{userId}/approve`, `POST .../members/{userId}/reject`, `PATCH .../members/{userId}/role`, `DELETE .../members/{userId}`, `POST /activity-groups/{groupId}/leave`. Someone who left or was rejected can send a new join request (it re-opens their old member row as pending, as a plain member); someone a manager removed gets `403 removed_from_group`, and anyone pending or confirmed `409 already_participating`.

**Who can read a group's templates and members**: a private group doesn't exist for anyone but its creator and confirmed members (`GET /activity-groups/{id}` is 404 to them), and neither do its templates (`GET .../templates`, `GET /templates/{id}`) or members (`GET .../members`, `GET .../members/{userId}`) - the same 404, with the same code as for an id that doesn't exist (`visibleGroup` in `application/authorization.go`). Members who aren't confirmed (pending requests, rejected, left, removed) are the managers' business, in public groups too: anyone but the creator and admins gets confirmed members only from the list (`?status=` anything else is `403 insufficient_role`) and 404 for such a row. Your own member row is always yours to read, whatever its status.

**Invites**: `POST /activity-groups/{groupId}/invites`, `GET /invites`, `POST /invites/{id}/accept`, `POST /invites/{id}/decline`. A manager can invite back, or add directly (`POST .../members`), anyone who left, was rejected or was removed - accepting re-opens their old member row as a confirmed plain member; someone pending or confirmed gets `409 user_already_member`.

**RSVP / attendees**: `POST/PUT/DELETE/GET /sessions/{sessionId}/rsvp`, `GET /sessions/{sessionId}/attendees`, `POST .../rsvp/{userId}/approve`, `POST .../rsvp/{userId}/reject`, `DELETE .../rsvp/{userId}` (remove a confirmed attendee — distinct from the no-`{userId}` self-cancel route).

**Page size:** every paginated list (`/sessions`, `/sessions/discover`, `/activity-groups`, `/activity-groups/discover`, `/activity-groups/{id}/members`, and account-profile's `/profiles` search) takes `limit` (default 20, **at most 100**: a larger value is cut to 100, `0` means the default, a negative or non-numeric one is `400`). The response's `limit` is the page size actually used. Parsed in one place, `api.ParsePageParams`. The repositories read a limit of 0 as "no LIMIT", which is why `0` must never reach them from a request.

`GET /sessions/{sessionId}/attendees` is **not paginated**: one response `{items: [...]}`, oldest first, capped at 200 rows (`application.MaxListedAttendees`; a warning is logged if a session ever hits it - it is a safety cap, not the session's capacity, which bounds only those going). `status` is repeatable (`?status=going&status=promoted&status=pending`), so a page needs one request for every status it shows; no `status` means every status the caller may see. Non-managers only ever get going/promoted/maybe - other requested statuses are dropped, the rest still returned - except their own row (`user_id` = themselves). An unknown status is `422 invalid_attendee_status`; `limit`/`page_token` are ignored.

`GET /invites` and `GET /session-invites` (the caller's own invites) are **not paginated** either: one response `{items: [...]}`, newest first, only `pending` invites that have not expired yet (an expired one stays `pending` until the expiry job runs, but is never listed), capped at 100 (`application.MaxListedInvites`, warning logged when hit). One pending invite per group/session and a 7-day expiry keep these lists short, so `items.length` is the exact count for a badge. `limit`/`page_token` are ignored.

**Team formation** (team sports only - see [Team formation and live updates](#team-formation-and-live-updates)): `POST/DELETE /sessions/{id}/teams` (DELETE = reset), `POST/GET/DELETE /sessions/{id}/draft`, `POST /sessions/{id}/draft/picks`, `POST/GET /sessions/{id}/proposals`, `PUT /sessions/{id}/proposals/vote` (`DELETE` takes your vote back), `DELETE /sessions/{id}/proposals/{proposalId}` (the author withdraws; withdrawing the last proposal cancels the round), `POST /sessions/{id}/proposals/close`, `GET /sessions/{id}/team-formation` (whole state as one document), `GET /sessions/{id}/events` (SSE stream of that document).

**Reports and blocks**: `POST /reports`, `GET /blocks`, `POST /blocks`, `DELETE /blocks/{accountId}` - see [Reports and blocks](#reports-and-blocks).

Service methods that exist but have **no route** (incomplete/parked, not necessarily broken): `CancelActivityGroup`, invite-link create/revoke/use (the `InviteLink` domain aggregate is fully built), `PromoteMember`/`DemoteMember` (only the generic `PATCH .../role` is exposed).

## Team formation and live updates

For team sports (basketball, football, volleyball) a session can be split into teams in three ways: a manager assigns people directly, a **captain draft** (a manager picks two captains who take turns picking from everyone going), or **proposals and voting** (anyone going proposes a full division, everyone going votes, a manager closes the round and the winner replaces the teams; a tie needs the manager to pick). Existing teams are never reset by merely suggesting a new division. While a round is open, a manager can't assign, move or unassign anyone by hand (`409 voting_open`): they close or reset the vote first, so nobody votes on teams that change underneath them. A manager may close a round nobody voted in: a lone proposal then wins, and with more options everything ties and they pick.

**Proposals and drafted teams:** the session records where its current teams came from (`teams_source`: `manual`, `draft`, `vote`; null without teams; exposed on the team-formation snapshot). Picked teams are not put to a vote: while the source is `draft` (including after a cancelled re-draft) `POST /sessions/{id}/proposals` returns 409 `teams_drafted`, until the teams are replaced by hand or by a vote, or reset.

**Duplicate proposals:** a round holds each division once - two proposals are the same when they put the same players together, whatever the order of players or teams (swapped teams only swap colors). Proposing a division the round already has adds nothing: its author gets `201` with the unchanged state (no event, no version bump), so a double tap or a retry after a timeout is safe; anyone else gets `409 duplicate_proposal` with `details.proposal_id`, so the client can offer a vote for it instead.

**Proposal limits:** a round holds at most 20 proposals, and at most 3 from one author. Over a limit, `POST /sessions/{id}/proposals` returns `409 round_proposal_limit` or `409 author_proposal_limit` with `details.limit` and changes nothing; a withdrawn proposal frees its place. A retry of your own proposal and `duplicate_proposal` still answer as above at the limit.

**Reset:** team formation goes back to its initial state ("as if there had never been a draft") - teams and team setup deleted, a running draft and an open vote cancelled, draft and vote history cleared (`GET /draft` is 404, proposals are allowed). It happens automatically whenever a confirmed attendee stops going (cancels, switches to Maybe/Not going, or is removed - any leaver, not just a team member; a joiner does not reset anything) and by hand with `DELETE /sessions/{id}/teams` (managers only, idempotent). It raises `activity.session.teams_reset` and everyone still going gets one `team_formation_reset` notification. When only ended drafts or rounds are left, a reset still clears them, but silently: no event and no notification.

**Round version:** the `version` of a voting response counts the changes to that one round and starts at 1 for every new round, so it goes backwards when a new round opens or a reset deletes the old ones. Compare it only between responses with the same `round_id`. The snapshot version of the team-formation document (below) is the one that orders changes across rounds.

Commands are plain REST; the stream below only tells clients that state changed.

### The SSE stream

`GET /api/v1/sessions/{id}/events` (via the gateway: `/activity/api/v1/sessions/{id}/events`) is a server-sent-events stream of the session's whole team-formation state.

- **Who can connect:** whoever can *see* the session - not only people who joined. A public session accepts any logged-in user; a private one only its creator and related users (group members, attendees, invitees), everyone else gets a 404. Joining is not required.
- **Who receives events:** every client with the stream open for that session. Being joined does not subscribe anyone; the client opens the stream (the mobile app does so while the draft or vote screen is showing). Someone on another screen, or with the app closed, gets nothing over SSE.
- **Who sees what:** events about people who are not going yet (join requests, the waitlist) reach only the session's managers and the person concerned; `manager_user_ids` is stripped for everyone else. The snapshot lists the people going (`going_user_ids`), never pending or waitlisted ones.
- **What is sent:** first a `snapshot` event (if a change committed just before connecting is still in flight it can come first, with a newer snapshot - the first event always holds the current state), then one event per change named after it (`draft.player_picked`, `voting.vote_cast`, `voting.tied`, `attendee.team_assigned`, ...). `data` is `{change, snapshot}`: the domain event plus the full state after it, the same document as `GET /sessions/{id}/team-formation` (`my_vote` is personalised per viewer). `id` is the snapshot version; clients ignore anything older than what they have. The version is the session's `formation_version`, a counter that database triggers bump in the same transaction as every write to the session or its teams, attendees, drafts and voting rows (deletes included). A snapshot reads it and the state in one REPEATABLE READ transaction, so a snapshot that saw more changes always has a higher version, on any instance and whichever snapshot started first. A reconnect starts from a fresh snapshot - there is no replay.
- **Keep-alive and ending:** a `: ping` comment every 20s. Before the server closes a stream it sends `disconnected` with a reason: `removed` (no longer able to see the session), `not_found`, `slow_consumer` (16+ updates behind), `server_shutdown` (reconnect to another instance), `token_expired` (the access token ran out - refresh it first, an expired one is a 401).
- **Latency:** an event reaches clients right after the change commits: the outbox publisher is woken by Postgres `NOTIFY` (see [outbox-publisher](../outbox-publisher/README.md)), publishes to NATS, and every activity instance fans it out to its own connected clients. The 5s outbox poll only matters if a `NOTIFY` is missed.
- **Multiple instances:** every instance subscribes to `activity.session.>` with a plain (non-durable) NATS subscription and only fans out to the clients connected to it.
- **Gateway:** the route is declared in `Route.StreamPaths`, so it is proxied without the gateway's 15s write timeout or per-service request timeout. The gateway forwards the token's expiry as `X-Token-Expires-At` (a client-sent value is dropped).
- **Metrics:** `text/event-stream` responses are counted but left out of the duration and size histograms.

### SSE is not the notification feed

| | SSE stream | In-app notification |
|---|---|---|
| Needs the app open on that screen | Yes - the stream must be open | No |
| Stored | No, live only | Yes (`notifications.notification`, read with `GET /notifications`) |
| Content | full team-formation snapshot | short item with `session_id` and a deep-link `screen` |
| Purpose | live screen updates | "something happened that concerns you" |

There is **no push yet** (push is a separate, unbuilt epic): a notification only shows when the app next fetches the feed. What each user gets, assuming they are going and sit on the session details screen with no stream open:

| Event | SSE | In-app notification |
|---|---|---|
| Draft started | no | only the two captains |
| Captain's turn to pick | no | only that captain |
| Draft completed | no | every drafted player |
| First proposal of a round | no | everyone going except the author |
| Further proposals, votes | no | no |
| Vote closed / cancelled | no | everyone going |
| Vote tied at Close | no | session managers except the one who pressed Close |

With the stream open, the same user gets every row above live as an SSE event.

Detailed behaviour (wire format, guarantees, timeouts, notification payloads) is in `.claude/docs/activity.md`.

## Domain model

- **ActivityGroup** — `draft → active → cancelled`, separately soft-deletable. `Visibility`: public/private. Only the creator can update (capacity included)/activate/cancel/delete/change visibility (no admin exception, unlike sessions).
- **Member** — join table linking a user to a group. `MemberRole`: creator/admin/member (`CanManageMembers()` true for creator+admin). `MemberStatus`: pending/confirmed/rejected/left/removed. Carries an `isPriority` flag (early RSVP access — bypasses a session's `open_at` gate).
- **Session** — one occurrence, either group-linked or fully standalone (`activityGroupID == nil`, always forced public). `scheduled → started → completed`, or `canceled` from either. `capacity` (nil = unlimited), `requiresApproval` (RSVP "going" creates a pending request instead of auto-joining), `openAt` (regular members wait, priority members bypass).
- **Attendee** — a user's RSVP on a session. `AttendeeStatus`: going/pending/not_going/maybe/promoted (going+promoted "hold a spot"). `AttendeeSource`: auto_confirmed/auto_pending (creator-added)/rsvp_manual/requested (new — pending approval). `Approve`/`Reject` resolve a pending request; `Remove` lets a manager kick an already-confirmed attendee (can't target the session creator).
- **GroupInvite** — direct user-to-user invite, 7-day expiry. pending/accepted/declined/expired.
- **InviteLink** — shareable tokenized link (32 random bytes, base64url), 7-day expiry, active/expired/revoked, with per-user usage tracking so a link works once per user. Fully built, not yet exposed over HTTP.
- **SessionTemplate** — recurring-session blueprint: optional `RecurrenceRule`, default capacity/location, `generatedUpTo` cron watermark.
- **RecurrenceRule** — daily/weekly/monthly + interval, optional day-of-week/day-of-month, time-of-day, optional end date.

## Reports and blocks

The App Store (guideline 1.2) and Google Play require a way to report objectionable content and to block abusive users in apps with user-generated content (`rekreativko-api-ep8.8`). Both live here, since this service owns the content and every list that would have to hide it. `application.ModerationService`, `interfaces/http/moderation_handler.go`.

**Report** - `POST /reports`:
```json
{ "target_type": "group", "target_id": "<uuid>", "reason": "spam", "note": "optional, max 1000 characters" }
```
`target_type`: `user`, `group` or `session`. `reason`: `spam`, `harassment`, `hate`, `violence`, `inappropriate`, `other`. → `201`. A group or session the reporter can't see is `404` with the same code as one that doesn't exist (`activity_group_not_found`, `session_not_found`); a reported account is not checked (this service keeps no account list). Reporting the same target while your report on it is still open is accepted and stores nothing (`uq_report_open`). Errors: `400 validation_error` for a missing or unknown field value, `422 cannot_report_self`. Reports go to `activity.report` with `status = 'open'`; the note is free text and is never logged. **Operators**: `activity_reports_created_total{target_type,reason}` counts new reports and the `ActivityReportReceived` alert (`observability/alerts/rekreativko.yml`) fires for an hour after one arrives; review with `SELECT * FROM activity.report WHERE status = 'open' ORDER BY created_at` and set `status = 'reviewed', reviewed_at = now()` when handled. There is no admin API or operator email yet - an email can follow once notifications has a real sender (`rekreativko-api-ep8.1`).

**Block** - `POST /blocks` `{ "account_id": "<uuid>" }` → `201` (again: no-op; yourself: `422 cannot_block_self`); `DELETE /blocks/{accountId}` → `200` (not blocked: no-op); `GET /blocks` → `{items: [{account_id, blocked_at}]}`, newest first, not paginated, at most 500 (`application.MaxListedBlocks`). Names come from account-profile's `GET /profiles?account_id=...`. A block (`activity.account_block`) means:
- **no invites between the two**, either way: group and session `SendInvite` answer `403 account_blocked` - the same code whichever side blocked, so the inviter doesn't learn they were blocked (`ensureNotBlocked`);
- **pending invites from the blocked account disappear** from the blocker's `GET /invites` and `GET /session-invites` (`inviteNotFromBlocked`); they still expire as usual;
- **the blocked account's groups and sessions are hidden from the blocker** in `GET /activity-groups/discover`, `GET /activity-groups`, `GET /sessions/discover` and `GET /sessions` (`groupNotHiddenByBlock`, `sessionNotHiddenByBlock` in `persistence/moderation_repo.go`) - **except** a group the blocker is a confirmed member of and a session they RSVP'd to or whose group they belong to: blocking hides new content, it doesn't throw anyone out of what they share. Direct fetches by id, member and attendee lists and profiles are unchanged.

## Authorization

**Status codes.** A signed-in caller who may not do something (not the creator, not a manager, an invite addressed to someone else) gets **403** with the code `unauthorized` (or `insufficient_role`), never 401. The mobile app answers any 401 by refreshing its token and, failing that, logging the user out, so 401 is reserved for a token the gateway refuses; `TestErrorMapper_NeverAnswers401` keeps this service from answering it. The code stays `unauthorized` because the app maps it to its own messages (session invites). Before this change these answered 401.

`MemberRole.CanManageMembers()` (creator/admin only) is the base check for most group operations. Sessions use a superset, `Session.canManageSession(userID, role)`:
```go
func (s *Session) canManageSession(userID uuid.UUID, userRole MemberRole) bool {
	if userRole.CanManageMembers() { return true }
	return s.createdByID == userID
}
```
This exists specifically for **standalone sessions**, where the creator has no group membership/role at all (`parseMemberRole("")` returns `("", nil)` rather than erroring) — a bare role check would incorrectly lock the creator out of managing their own session. Used by `Session.Update/SetVisibility/Cancel/Start` and by `Attendee.Approve/Reject/Remove`. **Not** used by `Session.Complete`, which still does a bare `CanManageMembers()` check — worth confirming whether a standalone session's creator can actually complete their own session (see [Known issues](#known-issues)).

## Domain events

Grouped by aggregate (see `activity/internal/domain/events.go` for full payload shapes):

- **ActivityGroup**: created, updated, published (a draft group activated by its creator), cancelled, deleted, visibility_changed (`recurrence_updated` constant exists but nothing emits it)
- **Member**: join_requested, joined, left, approved, rejected, removed, role_changed, priority_set, priority_removed
- **Invite**: sent, accepted, declined, expired
- **InviteLink**: created, used, revoked, expired
- **Session**: created, updated, started, cancelled, completed, expired, visibility_changed (`deleted` constant exists but nothing emits it)
- **Attendee**: auto_confirmed, rsvp_going, rsvp_not_going, rsvp_maybe, rsvp_auto_pending, promoted, join_requested, join_approved, join_rejected, removed
- **SessionTemplate**: created, activated, deactivated, deleted, updated
- **Account**: `activity.account.erased` (`account_id` only) - see [Account deletion and erasure](#account-deletion-and-erasure)
- **Team formation** (`activity.session.draft.*`, `voting.*`, `team*`, `attendee.team_*`): draft started, turn_changed, player_picked, completed, cancelled; voting opened, proposal_created, vote_cast, vote_retracted, proposal_withdrawn, closed, cancelled, tied; `teams_reset` (`voting.tied` is written in its own transaction because a tie rolls the close back; deduped per round and tied set); teams created, team assigned/changed. All of them also feed the SSE stream.

**Consumed** (durable consumers, `activity/internal/interfaces/events`): `identity.account.deleted` and `identity.account.erased`, see below.

## Account deletion and erasure

Identity's grace period is the only one; this service follows its two events (`application.AccountLifecycleService`). The decision on what an account created is dh7.3, in `.claude/docs/activity.md` ("Account erasure").

- **Deleted** (`identity.account.deleted`): the account goes into `deleted_account`, and from then on every request from it that changes something gets `403 account_deleted` (`RejectInactiveAccounts` - its access token is still valid for up to `JWT_ACCESS_TOKEN_DURATION`). Then, through the same service calls as when the user does it (so the usual events and notifications follow): its RSVPs to scheduled sessions are cancelled (`CancelRSVP` - the waitlist moves up, team formation resets), the invites it can still answer are declined, and it leaves every group it did not create. What it created - its groups, templates and sessions - keeps working for the other members until the erasure; a creator cannot leave its group anyway. Pending join requests, and invites and invite links it sent, are left as they are: they belong to the group. Others cannot create new data about the account either: inviting it (`InviteMember`, both `SendInvite`s) or approving a request it made before the deletion (`ApproveMember`, `ApproveAttendee`) fails with `409 account_deleted` (`ensureAccountActive`, `domain.ErrAccountDeleted`).
- **Erased** (`identity.account.erased`, at the end of the grace period): one transaction inserts the account into `erased_account` (if it was already there, this is a redelivery and nothing more happens), runs `persistence.accountErasureSteps` and raises `activity.account.erased` for identity's erasure tracking (`activity` is in identity's `ACCOUNT_ERASURE_CONTEXTS`):
  1. **what it created is deleted**: groups with `creator_id` = the account, templates and sessions it created (in any group) and every template and session of its groups, each with everything in it - members, invites, invite links and their uses, attendees, teams, drafts and picks, voting rounds, proposals and votes, statistics. Other members lose these from their history;
  2. **rows about it in others' records are deleted**: its memberships, invites it received, its invite-link uses and RSVPs it withdrew; reports it filed, reports about it or about anything step 1 deletes, and blocks it made or received;
  3. **rows where it is only an actor stay**: past attendance, draft captain and picks, proposals and votes, invites and invite links it sent keep its id - clients show a deleted user, and the id alone identifies nobody once identity has erased the account.

  Steps run children first (no `ON DELETE CASCADE`). `TestAccountErasureSteps_CoverEveryTable` fails until a new table is added to the steps or to `tablesKeptOnErasure`. `activity_accounts_erased_total` counts erasures.

A bad payload is dead-lettered; any other failure is retried - both operations are idempotent, and a redelivered deletion finishes what a failed one left.

## Configuration & schema

`PORT=8084` (api), no port for cron (one-shot). `SERVICE_NAME=activity` / `activity_cron`. Plus shared config (Postgres, NATS, gateway key, telemetry).

Schema (`activity` Postgres schema, one migration file): `activity_group`, `member`, `group_invites`, `group_invite_links`, `group_invite_link_usage`, `session_template`, `session`, `session_attendee`, `activity_group_statistics`, `session_statistics` (see [Known issues](#known-issues) — the two `*_statistics` tables are dead), `deleted_account`, `erased_account` (see above), `report`, `account_block` (see [Reports and blocks](#reports-and-blocks)), `event_outbox`.

## Known issues

- **Dead statistics subsystem.** `activity_group_statistics`/`session_statistics` tables and their domain types exist with rich update methods, but no application/repository code reads or writes them anywhere — looks like scaffolding that was never wired up.
- **`idx_attendees_confirmed_count` indexes the wrong status.** Defined as `WHERE status = 'confirmed'`, but `AttendeeStatus` has no `confirmed` value — the real "holds a spot" statuses are `going`/`promoted`, and the actual `CountConfirmedAttendees` query correctly checks those. The index is dead/never used.
- **A weekly `RecurrenceRule` has no start date.** With `interval > 1` the interval only applies when walking from an occurrence; from any other time the next occurrence is simply the next matching weekday.
- Service methods with no route yet (see API section) — may be intentionally incomplete rather than bugs; confirm before building against them.
