# 把一份数据扇出到多个下游（Pump/Sink）

场景：一份数据（审计日志、订单事件）要同时写到几个下游（对象存储、搜索、另一个服务），其中一个慢或失败不能拖住其它的。corekit 不提供这个功能，下面是用定时任务实现的写法，可以直接抄进项目再改。

Pump 从一处取出一批数据，交给每个 Sink。各下游的进度分开记录，这样失败的下游下次从自己的位置重试，成功的不会重复很多。

```go
// Package pump copies events from one source to several sinks.
package pump

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Event struct {
	ID   uint64
	Body []byte
}

// Source holds the events, and how far each sink has got.
type Source interface {
	// After returns up to limit events with an ID above id, in order.
	After(ctx context.Context, id uint64, limit int) ([]Event, error)
	Offset(ctx context.Context, sink string) (uint64, error)
	SetOffset(ctx context.Context, sink string, id uint64) error
}

// Sink is one downstream. Write must be idempotent: a batch whose offset
// was not saved is written again.
type Sink interface {
	Name() string
	Write(ctx context.Context, events []Event) error
}

const (
	batch   = 500
	timeout = 30 * time.Second // of one sink, below cron.timeout
)

// Run brings every sink up to date, side by side: one that is slow or
// fails holds up no other. It returns their errors joined.
func Run(ctx context.Context, src Source, sinks ...Sink) error {
	errs := make([]error, len(sinks))
	var wg sync.WaitGroup
	for i, s := range sinks {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			if err := drain(ctx, src, s); err != nil {
				errs[i] = fmt.Errorf("sink %s: %w", s.Name(), err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func drain(ctx context.Context, src Source, s Sink) error {
	at, err := src.Offset(ctx, s.Name())
	if err != nil {
		return err
	}
	for {
		events, err := src.After(ctx, at, batch)
		if err != nil || len(events) == 0 {
			return err
		}
		if err := s.Write(ctx, events); err != nil {
			return err
		}
		at = events[len(events)-1].ID
		if err := src.SetOffset(ctx, s.Name(), at); err != nil {
			return err
		}
	}
}
```

接到定时任务上（`internal/bootstrap/cron.go`）：

```go
jobs.Register("pump_events", "* * * * *")                                 // registerJobs
funcs["pump_events"] = func(ctx context.Context) error {                  // newScheduler
	return pump.Run(ctx, events, archive, search)
}
```

注意：

- **至少一次**：写完下游、还没记下进度时进程退出，这一批会再写一次，所以 `Write` 必须幂等，例如按事件 ID 覆盖写。
- **自增 ID 可能乱序提交**：较小的 ID 可能比较大的 ID 晚提交，从而被跳过。写入并发高时，只取几秒之前的事件，或改用在同一事务里写入的发件箱表。
- 要在事件产生后立刻送达，就给每个下游各投递一个异步任务（`worker.Client.Enqueue`），由队列分别重试，不需要 Pump。
