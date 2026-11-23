package models

import (
	"errors"
	"testing"
)

func TestAccountConnect(t *testing.T) {
	db := newTestDB(t)
	m := &AccountModel{DB: db}
	ctx := t.Context()
	alp := insertCompany(t, db, "alp")
	other := insertCompany(t, db, "other")

	err := m.Connect(ctx, alp, "fb1", "page1", "ig1", "alppouch", "token1")
	if err != nil {
		t.Fatal(err)
	}

	// Someone else at the company connects it again: the token is replaced
	err = m.Connect(ctx, alp, "fb2", "page1", "ig1", "alppouch", "token2")
	if err != nil {
		t.Fatal(err)
	}

	// Another company can't take it over
	err = m.Connect(ctx, other, "fb3", "page1", "ig1", "alppouch", "token3")
	if !errors.Is(err, ErrAccountTaken) {
		t.Fatalf("got %v, want ErrAccountTaken", err)
	}

	accounts, err := m.ForCompany(ctx, alp)
	if err != nil {
		t.Fatal(err)
	}
	want := Account{ID: 1, IGUserID: "ig1", Username: "alppouch", AccessToken: "token2"}
	if len(accounts) != 1 || accounts[0] != want {
		t.Errorf("got %+v, want [%+v]", accounts, want)
	}

	accounts, err = m.ForCompany(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 0 {
		t.Errorf("other company has %+v, want none", accounts)
	}
}

func TestAccountGet(t *testing.T) {
	db := newTestDB(t)
	m := &AccountModel{DB: db}
	ctx := t.Context()
	alp := insertCompany(t, db, "alp")

	err := m.Connect(ctx, alp, "fb1", "page1", "ig1", "alppouch", "token1")
	if err != nil {
		t.Fatal(err)
	}

	a, err := m.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if a.IGUserID != "ig1" || a.AccessToken != "token1" {
		t.Errorf("got %+v", a)
	}

	_, err = m.Get(ctx, 99)
	if !errors.Is(err, ErrNoRecord) {
		t.Errorf("got %v, want ErrNoRecord", err)
	}
}

func TestAccountAll(t *testing.T) {
	db := newTestDB(t)
	m := &AccountModel{DB: db}
	ctx := t.Context()
	alp := insertCompany(t, db, "alp")
	other := insertCompany(t, db, "other")

	for _, c := range []struct {
		company  int64
		ig, name string
	}{{alp, "ig1", "zed"}, {other, "ig2", "amy"}} {
		err := m.Connect(ctx, c.company, "fb", "page", c.ig, c.name, "token")
		if err != nil {
			t.Fatal(err)
		}
	}

	all, err := m.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Username != "amy" || all[1].Username != "zed" {
		t.Errorf("got %+v, want amy then zed", all)
	}
}

func TestCompanyForUser(t *testing.T) {
	db := newTestDB(t)
	m := &CompanyModel{DB: db}
	ctx := t.Context()
	alp := insertCompany(t, db, "alp")

	const user = "11111111-1111-1111-1111-111111111111"
	_, err := db.Exec(ctx, `INSERT INTO auth.users (id) VALUES ($1)`, user)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO company_users (user_id, company_id) VALUES ($1, $2)`, user, alp)
	if err != nil {
		t.Fatal(err)
	}

	id, err := m.ForUser(ctx, user)
	if err != nil || id != alp {
		t.Errorf("got %d, %v; want %d", id, err, alp)
	}

	_, err = m.ForUser(ctx, "22222222-2222-2222-2222-222222222222")
	if !errors.Is(err, ErrNoRecord) {
		t.Errorf("got %v, want ErrNoRecord", err)
	}
}
