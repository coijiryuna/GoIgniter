package system

import "testing"

type testEntity struct {
	BaseEntity
	ID   int    `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

func newTestEntity() *testEntity {
	entity := &testEntity{}
	entity.BaseEntity.Init(entity)
	return entity
}

func TestEntityFillAndTrackChanges(t *testing.T) {
	entity := newTestEntity()
	if err := entity.Fill(entity, map[string]any{"name": "Budi", "id": "7"}); err != nil {
		t.Fatal(err)
	}
	if entity.Name != "Budi" || entity.ID != 7 {
		t.Fatalf("unexpected entity values: %+v", entity)
	}
	if !entity.HasChanges() {
		t.Fatal("entity should have changes")
	}

	entity.ResetChanges(entity)
	if entity.HasChanges() {
		t.Fatal("changes should be reset")
	}
}

func TestEntityHydrateAndConvertDatabaseValues(t *testing.T) {
	entity := newTestEntity()
	if err := entity.Hydrate(entity, map[string]any{
		"id":   []byte("42"),
		"name": []byte("Admin"),
	}); err != nil {
		t.Fatal(err)
	}
	if entity.ID != 42 || entity.Name != "Admin" {
		t.Fatalf("unexpected hydrated values: %+v", entity)
	}
	if entity.HasChanges() {
		t.Fatal("hydration should not mark changes")
	}

	data := entity.ToMap(entity)
	if data["id"] != 42 || data["name"] != "Admin" {
		t.Fatalf("unexpected entity map: %+v", data)
	}
}
