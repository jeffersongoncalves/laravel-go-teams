![Laravel Go Teams](banners/laravel-go-teams.png)

# Laravel Go Teams

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-teams?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-teams/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-teams/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-teams/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-teams?style=flat-square)](LICENSE.md)

Teams for [Laravel for Go](https://go.laravel.com): personal teams, memberships, invitations by email and a current team per user, stored in the package's own tables. Users are referred to by their `int64` id, so it works with any user model.

Go port of [jeffersongoncalves/laravel-teams](https://github.com/jeffersongoncalves/laravel-teams).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-teams
```

```go
import "github.com/jeffersongoncalves/laravel-go-teams"

laravel.Options{
	Packages: []laravel.Package{teams.New()}, // migration
}
```

| Env | Default | |
|---|---|---|
| `TEAMS_PERSONAL_TEAMS` | `true` | `false` makes `CreatePersonal` do nothing |

Tables: `teams`, `membership`, `team_invitations` and `team_current` (the PHP package adds `users.current_team_id`; a table of its own keeps the package from depending on when the app creates `users`).

## Usage

```go
personal, err := teams.CreatePersonal(ctx, user.ID, user.Name) // "Taylor's Team"; call it after creating the user

acme, err := teams.CreateOwned(ctx, user.ID, "Acme")
err = acme.AddUser(ctx, 2)            // idempotent; the owner needs no membership
acme.Members(ctx)                     // [2]
acme.AllUsers(ctx)                    // [2, 1]: members plus the owner
acme.HasUser(ctx, 2)                  // owner or member
err = acme.RemoveUser(ctx, 2)         // also clears their current team when it was this one

invitation, err := acme.Invite(ctx, " Ada@Example.com ") // trimmed, lowercased, once per team
team, err := invitation.Accept(ctx, 5)

teams.Switch(ctx, 5, acme)            // false when they don't belong to it
teams.Current(ctx, 5)                 // without one, switches to their personal team
teams.AllOf(ctx, 5)                   // owned or member of
teams.OwnedBy(ctx, 1)
teams.PersonalOf(ctx, 1)

acme.CanUpdate(userID)                // policy: only the owner
acme.CanDelete()                      // policy: never a personal team
err = acme.DeleteCascade(ctx)         // memberships, invitations and current-team rows too
```

## Errors

Every database call returns an `error`; lookups return `nil` (not an error) when nothing matches, except `Invitation.Accept`, which returns `db.ErrNotFound` when the team is gone. Differences from the PHP package: no model hook creates the personal team (call `CreatePersonal`), the policy is two methods, and the counts cache is not ported.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
