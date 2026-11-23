package models

import (
	"errors"
	"slices"
	"testing"
)

func TestCategories(t *testing.T) {
	db := newTestDB(t)
	m := &CategoryModel{DB: db}
	ctx := t.Context()

	for _, name := range []string{"Brands", "Athletes"} {
		if err := m.Insert(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Insert(ctx, "Athletes"); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("duplicate insert: got %v, want ErrDuplicateName", err)
	}

	cats, err := m.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[0].Name != "Athletes" || cats[1].Name != "Brands" {
		t.Fatalf("got %+v, want Athletes then Brands", cats)
	}
	if len(cats[0].Members) != 0 {
		t.Errorf("new category has members %v", cats[0].Members)
	}
	athletes, brands := cats[0].ID, cats[1].ID

	for _, add := range []struct {
		id   int64
		name string
	}{{athletes, "zed"}, {athletes, "amy"}, {athletes, "amy"}, {brands, "amy"}} {
		if err := m.AddMember(ctx, add.id, add.name); err != nil {
			t.Fatal(err)
		}
	}

	cats, err = m.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"amy", "zed"}; !slices.Equal(cats[0].Members, want) {
		t.Errorf("Athletes = %v, want %v", cats[0].Members, want)
	}

	usernames, err := m.Usernames(ctx, []int64{athletes, brands})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"amy", "zed"}; !slices.Equal(usernames, want) {
		t.Errorf("Usernames = %v, want %v", usernames, want)
	}

	if err := m.RemoveMember(ctx, athletes, "zed"); err != nil {
		t.Fatal(err)
	}
	usernames, err = m.Usernames(ctx, []int64{athletes})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"amy"}; !slices.Equal(usernames, want) {
		t.Errorf("after remove = %v, want %v", usernames, want)
	}
}

func TestCategoryRename(t *testing.T) {
	db := newTestDB(t)
	m := &CategoryModel{DB: db}
	ctx := t.Context()

	for _, name := range []string{"Athletes", "Brands"} {
		if err := m.Insert(ctx, name); err != nil {
			t.Fatal(err)
		}
	}

	if err := m.Rename(ctx, 2, "Athletes"); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("got %v, want ErrDuplicateName", err)
	}
	if err := m.Rename(ctx, 2, "Shops"); err != nil {
		t.Fatal(err)
	}

	cats, err := m.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[1].Name != "Shops" {
		t.Errorf("got %+v, want Athletes and Shops", cats)
	}
}

func TestCategoryDelete(t *testing.T) {
	db := newTestDB(t)
	m := &CategoryModel{DB: db}
	ctx := t.Context()

	if err := m.Insert(ctx, "Athletes"); err != nil {
		t.Fatal(err)
	}
	if err := m.AddMember(ctx, 1, "amy"); err != nil {
		t.Fatal(err)
	}

	if err := m.Delete(ctx, 1); err != nil {
		t.Fatal(err)
	}

	cats, err := m.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 0 {
		t.Errorf("got %+v, want none", cats)
	}

	var members int
	err = db.QueryRow(ctx, `SELECT count(*) FROM category_members`).Scan(&members)
	if err != nil {
		t.Fatal(err)
	}
	if members != 0 {
		t.Errorf("%d members left, want the delete to cascade", members)
	}
}
