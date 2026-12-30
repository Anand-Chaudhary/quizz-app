package game

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	ExchangeName           = "quizz.events"
	RoutingKeyGameFinished = "game.finished"
)

type FinishedEvent struct {
	Event      string         `json:"event"`
	GameID     string         `json:"game_id"`
	Code       string         `json:"code"`
	QuizID     string         `json:"quiz_id"`
	HostID     string         `json:"host_id"`
	FinishedAt string         `json:"finished_at"`
	Players    []PlayerResult `json:"players"`
}

type Publisher interface {
	PublishGameFinished(ctx context.Context, ev FinishedEvent) error
	Close() error
}

type NoPublisher struct{}

func (NoPublisher) PublishGameFinished(ctx context.Context, ev FinishedEvent) error { return nil }
func (NoPublisher) Close() error                                                    { return nil }

type RabbitPublisher struct {
	url     string
	mu      sync.Mutex
	conn    *amqp.Connection
	channel *amqp.Channel
}

func NewRabbitPublisher(url string) (*RabbitPublisher, error) {
	p := &RabbitPublisher{url: url}
	if err := p.connect(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *RabbitPublisher) connect() error {
	conn, err := amqp.Dial(p.url)
	if err != nil {
		return err
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("rabbitmq channel: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		conn.Close()
		return fmt.Errorf("rabbitmq publisher confirms: %w", err)
	}
	if err := ch.ExchangeDeclare(ExchangeName, "topic", true, false, false, false, nil); err != nil {
		conn.Close()
		return fmt.Errorf("rabbitmq exchange: %w", err)
	}

	p.conn, p.channel = conn, ch
	return nil
}

func (p *RabbitPublisher) PublishGameFinished(ctx context.Context, ev FinishedEvent) error {
	ev.Event = RoutingKeyGameFinished
	body, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	err = p.publish(ctx, ev.GameID, body)
	if err != nil {
		p.closeLocked()
		if cerr := p.connect(); cerr != nil {
			return fmt.Errorf("reconnect: %v, original error: %w", cerr, err)
		}
		err = p.publish(ctx, ev.GameID, body)
	}
	return err
}

func (p *RabbitPublisher) publish(ctx context.Context, gameID string, body []byte) error {
	if p.channel == nil || p.channel.IsClosed() {
		return amqp.ErrClosed
	}
	dc, err := p.channel.PublishWithDeferredConfirmWithContext(ctx, ExchangeName, RoutingKeyGameFinished, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    gameID,
		Timestamp:    time.Now(),
		Body:         body,
	})
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	acked, err := dc.WaitContext(ctx)
	if err != nil {
		return err
	}

	if !acked {
		return fmt.Errorf("message not acknowledged by broker")
	}
	return nil
}

func (p *RabbitPublisher) closeLocked() {
	if p.conn != nil {
		p.conn.Close()
	}
	p.conn, p.channel = nil, nil
}

func (p *RabbitPublisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeLocked()
	return nil
}
