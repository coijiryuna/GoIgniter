package system

import (
	"reflect"
	"testing"
	"time"
)

type testUser struct {
	ID        int
	Name      string
	Email     string
	Age       int
	Active    bool
	CreatedAt time.Time
}

type testPost struct {
	ID     int
	Title  string
	Body   string
	UserID int
}

func TestFactory_DefineAndMake(t *testing.T) {
	factory := NewFactory()

	factory.Define(reflect.TypeOf(testUser{}), map[string]FactoryAttr{
		"Name":  RandomString(10),
		"Email": RandomEmail(),
		"Age":   RandomInt(18, 80),
		"Active": func() any { return true },
	})

	user, err := factory.Make(reflect.TypeOf(testUser{}))
	if err != nil {
		t.Fatalf("Make failed: %v", err)
	}

	u := user.(*testUser)
	if u.Name == "" {
		t.Error("Name should be generated")
	}
	if u.Email == "" {
		t.Error("Email should be generated")
	}
	if u.Age < 18 || u.Age > 80 {
		t.Errorf("Age out of range: %d", u.Age)
	}
	if !u.Active {
		t.Error("Active should be true")
	}
}

func TestFactory_MakeWithOverrides(t *testing.T) {
	factory := NewFactory()

	factory.Define(reflect.TypeOf(testUser{}), map[string]FactoryAttr{
		"Name":  RandomString(10),
		"Email": RandomEmail(),
		"Age":   RandomInt(18, 80),
	})

	user, err := factory.Make(reflect.TypeOf(testUser{}), map[string]any{
		"Name": "Custom Name",
		"Age":  25,
	})
	if err != nil {
		t.Fatalf("Make failed: %v", err)
	}

	u := user.(*testUser)
	if u.Name != "Custom Name" {
		t.Errorf("Expected Custom Name, got %s", u.Name)
	}
	if u.Age != 25 {
		t.Errorf("Expected age 25, got %d", u.Age)
	}
}

func TestFactory_MakeMany(t *testing.T) {
	factory := NewFactory()

	factory.Define(reflect.TypeOf(testUser{}), map[string]FactoryAttr{
		"Name": RandomString(10),
		"Email": RandomEmail(),
	})

	users, err := factory.MakeMany(reflect.TypeOf(testUser{}), 5)
	if err != nil {
		t.Fatalf("MakeMany failed: %v", err)
	}

	if len(users) != 5 {
		t.Errorf("Expected 5 users, got %d", len(users))
	}

	// Check uniqueness
	names := make(map[string]bool)
	for _, u := range users {
		user := u.(*testUser)
		if names[user.Name] {
			t.Error("Duplicate name generated")
		}
		names[user.Name] = true
	}
}

func TestFactory_Sequence(t *testing.T) {
	factory := NewFactory()

	for i := 1; i <= 5; i++ {
		val := factory.Sequence("test")
		if val != i {
			t.Errorf("Expected %d, got %d", i, val)
		}
	}

	factory.ResetSequence("test")
	val := factory.Sequence("test")
	if val != 1 {
		t.Errorf("Expected 1 after reset, got %d", val)
	}
}

func TestFactory_AfterMakeHook(t *testing.T) {
	factory := NewFactory()
	hookCalled := false

	factory.Define(reflect.TypeOf(testUser{}), map[string]FactoryAttr{
		"Name": RandomString(10),
	}).AfterMake(func(instance any) error {
		hookCalled = true
		u := instance.(*testUser)
		u.Name = "Modified by hook"
		return nil
	})

	user, err := factory.Make(reflect.TypeOf(testUser{}))
	if err != nil {
		t.Fatalf("Make failed: %v", err)
	}

	if !hookCalled {
		t.Error("AfterMake hook not called")
	}

	u := user.(*testUser)
	if u.Name != "Modified by hook" {
		t.Errorf("Hook didn't modify name: %s", u.Name)
	}
}

func TestFactory_GlobalState(t *testing.T) {
	factory := NewFactory()

	factory.SetGlobalState("tenant_id", 42)

	val, ok := factory.GetGlobalState("tenant_id")
	if !ok || val != 42 {
		t.Error("Global state not set correctly")
	}

	_, ok = factory.GetGlobalState("nonexistent")
	if ok {
		t.Error("Nonexistent key should return false")
	}
}

func TestFactory_BuiltinGenerators(t *testing.T) {
	// RandomString
	str := RandomString(10)().(string)
	if len(str) != 10 {
		t.Errorf("RandomString length: %d", len(str))
	}

	// RandomEmail
	email := RandomEmail()().(string)
	if !contains(email, "@example.com") {
		t.Errorf("RandomEmail format: %s", email)
	}

	// RandomInt
	for i := 0; i < 100; i++ {
		val := RandomInt(1, 10)().(int)
		if val < 1 || val > 10 {
			t.Errorf("RandomInt out of range: %d", val)
		}
	}

	// RandomFloat
	for i := 0; i < 100; i++ {
		val := RandomFloat(0.0, 1.0)().(float64)
		if val < 0.0 || val > 1.0 {
			t.Errorf("RandomFloat out of range: %f", val)
		}
	}

	// RandomBool
	val := RandomBool()().(bool)
	if !val && val != false {
		t.Error("RandomBool should return bool")
	}

	// RandomChoice
	choices := []any{"a", "b", "c"}
	choice := RandomChoice(choices...)().(string)
	found := false
	for _, c := range choices {
		if choice == c {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("RandomChoice returned invalid value: %v", choice)
	}

	// Now
	now := Now()().(time.Time)
	if now.IsZero() {
		t.Error("Now should return non-zero time.Time")
	}

	// TimeOffset
	offset := TimeOffset(time.Hour)().(time.Time)
	if offset.IsZero() {
		t.Error("TimeOffset should return non-zero time.Time")
	}

	// UUID
	uuid := UUID()().(string)
	if uuid == "" {
		t.Error("UUID should not be empty")
	}

	// IncrementingInt
	inc := IncrementingInt(100)
	for i := 0; i < 5; i++ {
		val := inc().(int)
		if val != 100+i {
			t.Errorf("IncrementingInt: expected %d, got %d", 100+i, val)
		}
	}

	// StaticValue
	static := StaticValue("constant")().(string)
	if static != "constant" {
		t.Error("StaticValue should return constant")
	}
}

func TestDefaultFactory_ConvenienceFunctions(t *testing.T) {
	DefaultFactory.ClearAllDefinitions()

	DefaultFactory.Define(reflect.TypeOf(testPost{}), map[string]FactoryAttr{
		"Title": RandomString(10),
		"Body":  RandomString(50),
	})

	post, err := Make(reflect.TypeOf(testPost{}))
	if err != nil {
		t.Fatalf("Make failed: %v", err)
	}

	p := post.(*testPost)
	if p.Title == "" {
		t.Error("Title should be generated")
	}

	posts, err := MakeMany(reflect.TypeOf(testPost{}), 3)
	if err != nil {
		t.Fatalf("MakeMany failed: %v", err)
	}

	if len(posts) != 3 {
		t.Errorf("Expected 3 posts, got %d", len(posts))
	}
}

func TestFactory_WithEntity(t *testing.T) {
	type UserEntity struct {
		BaseEntity
		Name  string `db:"name"`
		Email string `db:"email"`
	}

	factory := NewFactory()

	factory.Define(reflect.TypeOf(UserEntity{}), map[string]FactoryAttr{
		"Name":  RandomString(10),
		"Email": RandomEmail(),
	})

	user, err := factory.Make(reflect.TypeOf(UserEntity{}))
	if err != nil {
		t.Fatalf("Make failed: %v", err)
	}

	u := user.(*UserEntity)
	if u.Name == "" {
		t.Error("Name should be generated")
	}
	if u.Email == "" {
		t.Error("Email should be generated")
	}
}

func TestFactory_ErrorNotDefined(t *testing.T) {
	factory := NewFactory()

	_, err := factory.Make(reflect.TypeOf(struct{}{}))
	if err == nil {
		t.Error("Expected error for undefined factory")
	}

	_, ok := err.(ErrFactoryNotDefined)
	if !ok {
		t.Errorf("Expected ErrFactoryNotDefined, got %T", err)
	}
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}