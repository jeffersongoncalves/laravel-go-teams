// Package teams adds teams to Laravel for Go: personal teams, memberships, invitations and a
// current team per user, stored in the package's own tables.
//
// Users are referred to by their int64 id, so the package works with any user model. Call
// CreatePersonal right after creating a user (the PHP package did it in a model hook).
package teams

import (
	"context"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Config holds the package settings.
type Config struct {
	// TEAMS_PERSONAL_TEAMS, default true. When false, CreatePersonal does nothing.
	PersonalTeams bool
}

// Team is a team owned by UserID.
type Team struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	Name         string    `json:"name"`
	PersonalTeam bool      `json:"personal_team"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Team) TableName() string { return "teams" }

// Membership is a user's membership of a team (the owner has none: owning is enough).
type Membership struct {
	ID        int64     `json:"id"`
	TeamID    int64     `json:"team_id"`
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Membership) TableName() string { return "membership" }

// Invitation is an invitation to join a team, by email.
type Invitation struct {
	ID        int64     `json:"id"`
	TeamID    int64     `json:"team_id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Invitation) TableName() string { return "team_invitations" }

// CurrentTeam is the team a user is working in.
type CurrentTeam struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	TeamID    int64     `json:"team_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (CurrentTeam) TableName() string { return "team_current" }

// Package registers the migration and reads TEAMS_*.
type Package struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *Package {
	cfg := Config{PersonalTeams: true}
	for _, c := range configure {
		c(&cfg)
	}
	return &Package{configure: configure, config: cfg}
}

// Register reads TEAMS_PERSONAL_TEAMS and adds the migration.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := Config{PersonalTeams: app.Env().Bool("TEAMS_PERSONAL_TEAMS", true)}
	for _, c := range p.configure {
		c(&cfg)
	}
	p.config = cfg
	app.Services(p)
	app.Migrations(Migrations...)
	return nil
}

// From resolves the registered package.
func From(ctx context.Context) *Package { return laravel.ServicesOf[*Package](ctx) }

// CreateOwned creates a team owned by owner.
func CreateOwned(ctx context.Context, owner int64, name string) (*Team, error) {
	team := Team{UserID: owner, Name: name}
	if err := model.Create(ctx, &team); err != nil {
		return nil, err
	}
	return &team, nil
}

// CreatePersonal creates user's personal team, named "{first name}'s Team". nil when personal
// teams are off.
func CreatePersonal(ctx context.Context, user int64, userName string) (*Team, error) {
	if !From(ctx).config.PersonalTeams {
		return nil, nil
	}
	first, _, _ := strings.Cut(userName, " ")
	team := Team{UserID: user, Name: first + "'s Team", PersonalTeam: true}
	if err := model.Create(ctx, &team); err != nil {
		return nil, err
	}
	return &team, nil
}

func first[T any](ctx context.Context, q *model.Builder[T]) (*T, error) {
	row, err := q.First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Find returns the team, or nil.
func Find(ctx context.Context, id int64) (*Team, error) {
	return first(ctx, model.Query[Team]().WhereEq("id", id))
}

// OwnedBy returns the teams user owns.
func OwnedBy(ctx context.Context, user int64) ([]Team, error) {
	return model.Query[Team]().WhereEq("user_id", user).OrderBy("id").Get(ctx)
}

// PersonalOf returns user's personal team, or nil.
func PersonalOf(ctx context.Context, user int64) (*Team, error) {
	return first(ctx, model.Query[Team]().WhereEq("user_id", user).WhereEq("personal_team", true))
}

// AllOf returns the teams user owns or is a member of.
func AllOf(ctx context.Context, user int64) ([]Team, error) {
	memberOf, err := model.Query[Membership]().WhereEq("user_id", user).Pluck[int64](ctx, "team_id")
	if err != nil {
		return nil, err
	}
	q := model.Query[Team]().WhereGroup(func(q *model.Builder[Team]) *model.Builder[Team] {
		q = q.WhereEq("user_id", user)
		if len(memberOf) > 0 {
			q = q.OrWhereGroup(func(q *model.Builder[Team]) *model.Builder[Team] { return q.WhereIn("id", memberOf) })
		}
		return q
	})
	return q.OrderBy("id").Get(ctx)
}

// IsOwnedBy reports whether user owns the team.
func (t *Team) IsOwnedBy(user int64) bool { return t.UserID == user }

func (t *Team) membership(user int64) *model.Builder[Membership] {
	return model.Query[Membership]().WhereEq("team_id", t.ID).WhereEq("user_id", user)
}

// HasUser reports whether user owns the team or is a member.
func (t *Team) HasUser(ctx context.Context, user int64) (bool, error) {
	if t.IsOwnedBy(user) {
		return true, nil
	}
	return t.membership(user).Exists(ctx)
}

// Members returns the member ids (without the owner).
func (t *Team) Members(ctx context.Context) ([]int64, error) {
	return model.Query[Membership]().WhereEq("team_id", t.ID).OrderBy("id").Pluck[int64](ctx, "user_id")
}

// AllUsers returns every member plus the owner.
func (t *Team) AllUsers(ctx context.Context) ([]int64, error) {
	users, err := t.Members(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if u == t.UserID {
			return users, nil
		}
	}
	return append(users, t.UserID), nil
}

// AddUser adds user as a member. Adding the owner or an existing member does nothing.
func (t *Team) AddUser(ctx context.Context, user int64) error {
	has, err := t.HasUser(ctx, user)
	if err != nil || has {
		return err
	}
	return model.Create(ctx, &Membership{TeamID: t.ID, UserID: user})
}

// RemoveUser removes user's membership, and clears their current team when it was this one.
func (t *Team) RemoveUser(ctx context.Context, user int64) error {
	if _, err := model.Query[CurrentTeam]().WhereEq("user_id", user).WhereEq("team_id", t.ID).Delete(ctx); err != nil {
		return err
	}
	_, err := t.membership(user).Delete(ctx)
	return err
}

// Invite invites email (once per team; trimmed and lowercased).
func (t *Team) Invite(ctx context.Context, email string) (*Invitation, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	existing, err := first(ctx, model.Query[Invitation]().WhereEq("team_id", t.ID).WhereEq("email", email))
	if err != nil || existing != nil {
		return existing, err
	}
	invitation := Invitation{TeamID: t.ID, Email: email}
	if err := model.Create(ctx, &invitation); err != nil {
		return nil, err
	}
	return &invitation, nil
}

// Invitations returns the pending invitations.
func (t *Team) Invitations(ctx context.Context) ([]Invitation, error) {
	return model.Query[Invitation]().WhereEq("team_id", t.ID).OrderBy("id").Get(ctx)
}

// CanUpdate is the policy: only the owner may update the team.
func (t *Team) CanUpdate(user int64) bool { return t.IsOwnedBy(user) }

// CanDelete is the policy: a personal team can't be deleted.
func (t *Team) CanDelete() bool { return !t.PersonalTeam }

// DeleteCascade deletes the team with its memberships, invitations and current-team rows.
func (t *Team) DeleteCascade(ctx context.Context) error {
	if _, err := model.Query[Membership]().WhereEq("team_id", t.ID).Delete(ctx); err != nil {
		return err
	}
	if _, err := model.Query[Invitation]().WhereEq("team_id", t.ID).Delete(ctx); err != nil {
		return err
	}
	if _, err := model.Query[CurrentTeam]().WhereEq("team_id", t.ID).Delete(ctx); err != nil {
		return err
	}
	_, err := model.Query[Team]().WhereEq("id", t.ID).Delete(ctx)
	return err
}

// Accept adds user to the team and deletes the invitation. db.ErrNotFound when the team is gone.
func (i *Invitation) Accept(ctx context.Context, user int64) (*Team, error) {
	team, err := model.Find[Team](ctx, i.TeamID)
	if err != nil {
		return nil, err
	}
	if err := team.AddUser(ctx, user); err != nil {
		return nil, err
	}
	if _, err := model.Query[Invitation]().WhereEq("id", i.ID).Delete(ctx); err != nil {
		return nil, err
	}
	return &team, nil
}

// Switch makes team user's current team. false (and nothing changes) when they don't belong
// to it.
func Switch(ctx context.Context, user int64, team *Team) (bool, error) {
	has, err := team.HasUser(ctx, user)
	if err != nil || !has {
		return false, err
	}
	current, err := first(ctx, model.Query[CurrentTeam]().WhereEq("user_id", user))
	if err != nil {
		return false, err
	}
	if current != nil {
		return true, model.Update(ctx, current, db.Values{"team_id": team.ID})
	}
	return true, model.Create(ctx, &CurrentTeam{UserID: user, TeamID: team.ID})
}

// Current returns user's current team. Without one, it switches to their personal team (as PHP
// does); nil when there's neither.
func Current(ctx context.Context, user int64) (*Team, error) {
	current, err := first(ctx, model.Query[CurrentTeam]().WhereEq("user_id", user))
	if err != nil {
		return nil, err
	}
	if current != nil {
		if team, err := Find(ctx, current.TeamID); err != nil || team != nil {
			return team, err
		}
	}
	personal, err := PersonalOf(ctx, user)
	if err != nil || personal == nil {
		return nil, err
	}
	if _, err := Switch(ctx, user, personal); err != nil {
		return nil, err
	}
	return personal, nil
}

// Migrations creates the tables; Register adds them. The PHP package adds
// users.current_team_id; a table of its own keeps the package from depending on when the app
// creates users.
var Migrations = []db.Migration{{Name: "2026_12_02_000000_create_teams_tables", Run: createTables}}

func createTables(ctx context.Context) error {
	if err := schema.Create(ctx, "teams", func(t *schema.Blueprint) {
		t.ID()
		t.BigInteger("user_id").Index()
		t.String("name")
		t.Boolean("personal_team").Default(false)
		t.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "membership", func(t *schema.Blueprint) {
		t.ID()
		t.BigInteger("team_id").Index()
		t.BigInteger("user_id").Index()
		t.Timestamps()
		t.Unique("team_id", "user_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "team_invitations", func(t *schema.Blueprint) {
		t.ID()
		t.BigInteger("team_id").Index()
		t.String("email")
		t.Timestamps()
		t.Unique("team_id", "email")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "team_current", func(t *schema.Blueprint) {
		t.ID()
		t.BigInteger("user_id").Unique()
		t.BigInteger("team_id")
		t.Timestamps()
	})
}
