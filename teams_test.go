package teams_test

import (
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/jeffersongoncalves/laravel-go-teams"
)

func newApp(t *testing.T, personalTeams string) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{teams.New()},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":         "sqlite::memory:",
		"TEAMS_PERSONAL_TEAMS": personalTeams,
	}), laraveltest.RefreshDatabase)
}

// must panics on err, which fails the test.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestPersonalTeamMembershipAndCurrentTeam(t *testing.T) {
	ctx := newApp(t, "true").Context()

	personal := must(teams.CreatePersonal(ctx, 1, "Taylor Otwell"))
	if personal.Name != "Taylor's Team" || !personal.PersonalTeam || personal.CanDelete() {
		t.Fatalf("personal = %+v", personal)
	}
	// No current team yet: falls back to (and switches to) the personal team.
	if current := must(teams.Current(ctx, 1)); current.ID != personal.ID {
		t.Errorf("current = %+v", current)
	}

	acme := must(teams.CreateOwned(ctx, 1, "Acme"))
	for _, user := range []int64{2, 2, 1} { // idempotent; the owner needs no membership
		if err := acme.AddUser(ctx, user); err != nil {
			t.Fatal(err)
		}
	}
	if members := must(acme.Members(ctx)); !slices.Equal(members, []int64{2}) {
		t.Errorf("members = %v", members)
	}
	if all := must(acme.AllUsers(ctx)); !slices.Equal(all, []int64{2, 1}) {
		t.Errorf("all users = %v", all)
	}
	if !must(acme.HasUser(ctx, 2)) || must(acme.HasUser(ctx, 3)) {
		t.Error("HasUser")
	}
	if !acme.CanUpdate(1) || acme.CanUpdate(2) || !acme.CanDelete() {
		t.Error("policy")
	}

	if !must(teams.Switch(ctx, 2, acme)) || must(teams.Switch(ctx, 3, acme)) {
		t.Error("only members switch")
	}
	if current := must(teams.Current(ctx, 2)); current == nil || current.ID != acme.ID {
		t.Errorf("current = %+v", current)
	}
	if all := must(teams.AllOf(ctx, 2)); len(all) != 1 || all[0].ID != acme.ID {
		t.Errorf("AllOf = %+v", all)
	}

	if err := acme.RemoveUser(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if must(acme.HasUser(ctx, 2)) {
		t.Error("still a member")
	}
	if current := must(teams.Current(ctx, 2)); current != nil {
		t.Error("removal clears the current team")
	}
}

func TestInvitationsAndCascadingDelete(t *testing.T) {
	ctx := newApp(t, "false").Context()

	if team := must(teams.CreatePersonal(ctx, 1, "Taylor")); team != nil {
		t.Error("personal teams off")
	}
	acme := must(teams.CreateOwned(ctx, 1, "Acme"))
	invitation := must(acme.Invite(ctx, " Ada@Example.com "))
	if invitation.Email != "ada@example.com" {
		t.Errorf("email = %q", invitation.Email)
	}
	if again := must(acme.Invite(ctx, "ada@example.com")); again.ID != invitation.ID {
		t.Error("invited twice")
	}

	joined := must(invitation.Accept(ctx, 5))
	if joined.ID != acme.ID || !must(acme.HasUser(ctx, 5)) || len(must(acme.Invitations(ctx))) != 0 {
		t.Error("accept")
	}

	must(teams.Switch(ctx, 5, acme))
	if err := acme.DeleteCascade(ctx); err != nil {
		t.Fatal(err)
	}
	if team := must(teams.Find(ctx, acme.ID)); team != nil {
		t.Error("team still there")
	}
	if current := must(teams.Current(ctx, 5)); current != nil {
		t.Error("current team still set")
	}
}
