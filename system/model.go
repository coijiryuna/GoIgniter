package system

import (
	"fmt"
	"reflect"
)

type modelEntity interface {
	ChangedFields() []string
	HasChanges() bool
	ResetChanges(any)
}

type modelEntityHydrator interface {
	Hydrate(any, map[string]any) error
}

// BaseModel provides shared CRUD operations for Entity-backed models.
type BaseModel struct {
	DB         *DB
	TableName  string
	PrimaryKey string
	Dispatcher *EventDispatcher
}

func NewBaseModel(db *DB, tableName string) *BaseModel {
	return &BaseModel{
		DB:         db,
		TableName:  tableName,
		PrimaryKey: "id",
		Dispatcher: DefaultDispatcher,
	}
}

// SetDispatcher sets a custom event dispatcher for this model.
func (m *BaseModel) SetDispatcher(dispatcher *EventDispatcher) {
	m.Dispatcher = dispatcher
}

// dispatchEvent dispatches a model event if a dispatcher is available.
func (m *BaseModel) dispatchEvent(eventName string, data ModelEventData) {
	if m.Dispatcher != nil {
		m.Dispatcher.DispatchModelEvent(eventName, data)
	}
}

func (m *BaseModel) Find(id any) ([]map[string]any, error) {
	return m.DB.Table(m.TableName).Where(m.PrimaryKey, id).Limit(1).Get()
}

// FindInto loads a row and hydrates a BaseEntity-backed destination.
func (m *BaseModel) FindInto(id any, destination any) (bool, error) {
	if isNilEntityValue(destination) {
		return false, fmt.Errorf("destination must be a non-nil entity pointer")
	}
	hydrator, ok := destination.(modelEntityHydrator)
	if !ok {
		return false, fmt.Errorf("destination must embed BaseEntity")
	}
	rows, err := m.Find(id)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	if err := hydrator.Hydrate(destination, rows[0]); err != nil {
		return false, err
	}
	return true, nil
}

// FindAllInto loads rows into a slice of BaseEntity-backed values or pointers.
func (m *BaseModel) FindAllInto(destination any, limit int) error {
	if isNilEntityValue(destination) {
		return fmt.Errorf("destination must be a non-nil pointer to a slice")
	}
	slicePointer := reflect.ValueOf(destination)
	if slicePointer.Kind() != reflect.Ptr || slicePointer.Elem().Kind() != reflect.Slice {
		return fmt.Errorf("destination must be a pointer to a slice")
	}
	rows, err := m.FindAll(limit)
	if err != nil {
		return err
	}
	sliceType := slicePointer.Elem().Type()
	elementType := sliceType.Elem()
	values := reflect.MakeSlice(sliceType, 0, len(rows))
	for _, row := range rows {
		entityType := elementType
		if entityType.Kind() == reflect.Ptr {
			entityType = entityType.Elem()
		}
		entityPointer := reflect.New(entityType)
		hydrator, ok := entityPointer.Interface().(modelEntityHydrator)
		if !ok {
			return fmt.Errorf("slice element type %s must embed BaseEntity", elementType)
		}
		if err := hydrator.Hydrate(entityPointer.Interface(), row); err != nil {
			return err
		}
		if elementType.Kind() == reflect.Ptr {
			values = reflect.Append(values, entityPointer)
		} else {
			values = reflect.Append(values, entityPointer.Elem())
		}
	}
	slicePointer.Elem().Set(values)
	return nil
}

func (m *BaseModel) FindAll(limit int) ([]map[string]any, error) {
	builder := m.DB.Table(m.TableName)
	if limit > 0 {
		builder.Limit(limit)
	}
	return builder.Get()
}

func (m *BaseModel) Paginate(page, perPage int) (*PageResult, error) {
	return m.DB.Table(m.TableName).Paginate(page, perPage)
}

func (m *BaseModel) Save(entity any) (int64, error) {
	data := StructToMap(entity)
	delete(data, m.PrimaryKey)
	if len(data) == 0 {
		return 0, fmt.Errorf("cannot save entity without data")
	}

	m.dispatchEvent(EventModelCreating, ModelEventData{
		Model: entity,
		Table: m.TableName,
		Changes: data,
	})

	id, err := m.DB.Table(m.TableName).InsertGetID(data, m.PrimaryKey)
	if err != nil {
		return 0, err
	}

	if tracked, ok := entity.(modelEntity); ok {
		tracked.ResetChanges(entity)
	}

	m.dispatchEvent(EventModelCreated, ModelEventData{
		Model: entity,
		Table: m.TableName,
		ID:    id,
		Changes: data,
	})

	return id, nil
}

func (m *BaseModel) Update(id any, data map[string]any) (int64, error) {
	return m.DB.Table(m.TableName).Update(id, m.PrimaryKey, data)
}

// UpdateEntity persists only fields changed through BaseEntity.Set or Fill.
func (m *BaseModel) UpdateEntity(id any, entity any) (int64, error) {
	if entity == nil || (reflect.ValueOf(entity).Kind() == reflect.Ptr && reflect.ValueOf(entity).IsNil()) {
		return 0, fmt.Errorf("entity must be a non-nil entity pointer")
	}
	tracked, ok := entity.(modelEntity)
	if !ok {
		return 0, fmt.Errorf("entity must embed BaseEntity")
	}
	if !tracked.HasChanges() {
		return 0, nil
	}
	allFields := StructToMap(entity)
	changedFields := tracked.ChangedFields()
	data := make(map[string]any, len(changedFields))
	for _, column := range changedFields {
		if column == m.PrimaryKey {
			continue
		}
		value, exists := allFields[column]
		if !exists {
			return 0, fmt.Errorf("changed entity field %q is unavailable", column)
		}
		data[column] = value
	}
	if len(data) == 0 {
		return 0, nil
	}

	m.dispatchEvent(EventModelUpdating, ModelEventData{
		Model:   entity,
		Table:   m.TableName,
		ID:      id,
		Changes: data,
	})

	affected, err := m.Update(id, data)
	if err != nil {
		return 0, err
	}
	if affected > 0 {
		tracked.ResetChanges(entity)

		m.dispatchEvent(EventModelUpdated, ModelEventData{
			Model:   entity,
			Table:   m.TableName,
			ID:      id,
			Changes: data,
		})
	}
	return affected, nil
}

func (m *BaseModel) Delete(id any) (int64, error) {
	m.dispatchEvent(EventModelDeleting, ModelEventData{
		Table: m.TableName,
		ID:    id,
	})

	affected, err := m.DB.Table(m.TableName).Delete(id, m.PrimaryKey)
	if err != nil {
		return 0, err
	}

	if affected > 0 {
		m.dispatchEvent(EventModelDeleted, ModelEventData{
			Table: m.TableName,
			ID:    id,
		})
	}

	return affected, nil
}

func isNilEntityValue(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
