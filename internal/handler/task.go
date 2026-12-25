package handler

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hongling2511/corekit-template/internal/service"
	"github.com/hongling2511/corekit-template/internal/task"
	"github.com/hongling2511/corekit/httpx"
	"github.com/hongling2511/corekit/worker"
)

// TaskHandler queues the program's tasks and lists the dead ones; gin.Context
// stops here.
type TaskHandler struct {
	users *service.UserService
	queue *worker.Client
}

// NewTaskHandler returns the handler over what it is given.
func NewTaskHandler(users *service.UserService, queue *worker.Client) *TaskHandler {
	return &TaskHandler{users: users, queue: queue}
}

// Routes adds the routes to r.
func (h *TaskHandler) Routes(r gin.IRouter) {
	r.POST("/users/:id/welcome", h.welcome)
	r.GET("/tasks/dead", h.dead)
}

type queuedTask struct {
	TaskID string `json:"task_id"`
}

// welcome queues the welcome message of the user with id and answers at
// once; a worker sends it.
func (h *TaskHandler) welcome(c *gin.Context) {
	ctx := c.Request.Context()
	u, err := h.users.Get(ctx, c.Param("id"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	payload, err := json.Marshal(task.WelcomePayload(u))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	id, err := h.queue.Enqueue(ctx, task.Welcome, payload)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, queuedTask{TaskID: id})
}

// deadTask is what the anonymous listing shows of a dead task: never its
// payload or its last error, which may hold personal or internal details.
type deadTask struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Retried  int       `json:"retried"`
	FailedAt time.Time `json:"failed_at"`
}

// dead lists a page of the dead tasks, the most recent failure first.
func (h *TaskHandler) dead(c *gin.Context) {
	page, err := httpx.BindPage(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	tasks, total, err := h.queue.DeadTaskPage(c.Request.Context(), page.Number, page.Size)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items := make([]deadTask, 0, len(tasks))
	for _, t := range tasks {
		items = append(items, deadTask{ID: t.ID, Type: t.Type, Retried: t.Retried, FailedAt: t.FailedAt})
	}
	httpx.List(c, items, total)
}
