package domain

import "time"

// TaskStatus статус задачи
type TaskStatus string

const (
	StatusTodo       TaskStatus = "todo"
	StatusInProgress TaskStatus = "in_progress"
	StatusDone       TaskStatus = "done"
)

func (s TaskStatus) Valid() bool {
	switch s {
	case StatusTodo, StatusInProgress, StatusDone:
		return true
	default:
		return false
	}
}

// Task - задача команды
type Task struct {
	ID          int64
	TeamID      int64
	Title       string
	Description string
	Status      TaskStatus
	AssigneeID  *int64
	CreatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CreateTaskInput - входные данные создания задачи
type CreateTaskInput struct {
	TeamID      int64
	Title       string
	Description string
	Status      TaskStatus
	AssigneeID  *int64
	CreatedBy   int64
}

// UpdateTaskInput - входные данные обновления задачи (если nil, то поле не меняется)
type UpdateTaskInput struct {
	Title       *string
	Description *string
	Status      *TaskStatus
	AssigneeID  *int64
	ActorID     int64
}

// TaskFilter - фильтры и пагинация для списка задач
type TaskFilter struct {
	TeamID     int64
	Status     *TaskStatus
	AssigneeID *int64
	Limit      int
	Offset     int
}

// TaskPage - страница задач с метаданными пагинации
type TaskPage struct {
	Items  []*Task
	Limit  int
	Offset int
	Total  int
}

// TaskHistoryEntry запись истории изменений задачи (аудит)
type TaskHistoryEntry struct {
	ID        int64
	TaskID    int64
	ChangedBy int64
	Field     string
	OldValue  string
	NewValue  string
	ChangedAt time.Time
}

// Comment комментарий к задаче
type Comment struct {
	ID        int64
	TaskID    int64
	UserID    int64
	Body      string
	CreatedAt time.Time
}

// CreateCommentInput входные данные создания комментария
type CreateCommentInput struct {
	TaskID int64
	UserID int64
	Body   string
}
