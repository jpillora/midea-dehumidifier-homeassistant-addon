package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type mqttService struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	SSL      bool   `json:"ssl"`
}

func supervisorMQTT(ctx context.Context, token string) (mqttService, error) {
	if token == "" {
		return mqttService{}, errors.New("missing Supervisor token")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://supervisor/services/mqtt", nil)
	if err != nil {
		return mqttService{}, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return mqttService{}, fmt.Errorf("get Supervisor MQTT service: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return mqttService{}, fmt.Errorf("Supervisor MQTT service returned HTTP %d", response.StatusCode)
	}
	var envelope struct {
		Result string      `json:"result"`
		Data   mqttService `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return mqttService{}, fmt.Errorf("decode Supervisor MQTT service: %w", err)
	}
	if envelope.Result != "ok" || envelope.Data.Host == "" || envelope.Data.Port < 1 || envelope.Data.Port > 65535 {
		return mqttService{}, errors.New("the Supervisor MQTT service is unavailable")
	}
	return envelope.Data, nil
}

type command struct {
	topic, value string
}

type bridge struct {
	client    mqtt.Client
	reconnect chan struct{}
	commands  chan command
}

func connect(ctx context.Context, svc mqttService) (*bridge, error) {
	b := &bridge{reconnect: make(chan struct{}, 1), commands: make(chan command, 16)}
	scheme := "tcp"
	if svc.SSL {
		scheme = "tls"
	}
	options := mqtt.NewClientOptions().
		AddBroker(scheme+"://"+net.JoinHostPort(svc.Host, strconv.Itoa(svc.Port))).
		SetClientID(baseTopic).
		SetUsername(svc.Username).
		SetPassword(svc.Password).
		SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12}).
		SetAutoReconnect(true).
		SetConnectTimeout(8*time.Second).
		SetWriteTimeout(5*time.Second).
		SetWill(statusTopic, "offline", 1, true).
		SetOnConnectHandler(func(mqtt.Client) {
			select {
			case b.reconnect <- struct{}{}:
			default:
			}
		})
	b.client = mqtt.NewClient(options)
	if err := wait(ctx, b.client.Connect()); err != nil {
		b.client.Disconnect(0)
		return nil, fmt.Errorf("connect to MQTT: %w", err)
	}
	return b, nil
}

func (b *bridge) setup(ctx context.Context, configs map[string]fields) error {
	if err := b.publish(ctx, statusTopic, []byte("offline")); err != nil {
		return err
	}
	if err := wait(ctx, b.client.SubscribeMultiple(map[string]byte{powerTopic: 1, humidityTopic: 1}, b.receive)); err != nil {
		return err
	}
	for topic, config := range configs {
		data, err := json.Marshal(config)
		if err != nil {
			return err
		}
		if err := b.publish(ctx, topic, data); err != nil {
			return err
		}
	}
	return nil
}

func (b *bridge) receive(_ mqtt.Client, message mqtt.Message) {
	if message.Retained() || len(message.Payload()) > 16 {
		return
	}
	select {
	case b.commands <- command{message.Topic(), string(message.Payload())}:
	default:
		log.Print("MQTT command queue is full")
	}
}

func (b *bridge) publish(ctx context.Context, topic string, data []byte) error {
	if !b.client.IsConnectionOpen() {
		return errors.New("MQTT disconnected")
	}
	return wait(ctx, b.client.Publish(topic, 1, true, data))
}

func (b *bridge) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = b.publish(ctx, statusTopic, []byte("offline"))
	b.client.Disconnect(250)
}

func wait(ctx context.Context, token mqtt.Token) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	}
}
