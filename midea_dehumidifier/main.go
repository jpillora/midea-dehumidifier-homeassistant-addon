package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jpillora/midea-dehumidifier-go-sdk/pkg/midea"
)

var version = "dev"

type options struct {
	Address      string `json:"address"`
	Name         string `json:"name"`
	Model        string `json:"model"`
	DeviceID     uint64 `json:"device_id"`
	PollInterval int    `json:"poll_interval"`
	Token        string `json:"token"`
	Key          string `json:"key"`
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	cfg := options{Name: "Dehumidifier", PollInterval: 30}
	data, err := os.ReadFile("/data/options.json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	ip, err := netip.ParseAddr(cfg.Address)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || cfg.PollInterval < 15 || cfg.PollInterval > 3600 {
		return errors.New("configure a unicast IPv4 address and a poll interval from 15 to 3600 seconds")
	}
	log.Printf("Midea Dehumidifier add-on %s", version)

	device := midea.Device{Endpoint: netip.AddrPortFrom(ip, 6444), ID: cfg.DeviceID,
		Model: cfg.Model, Type: midea.DehumidifierType, Protocol: 3}
	if cfg.DeviceID == 0 || cfg.Token == "" || cfg.Key == "" {
		device, err = midea.Discover(ctx, ip)
		if err != nil {
			return fmt.Errorf("discover dehumidifier: %w", err)
		}
		if device.Type != midea.DehumidifierType || device.Protocol != 3 {
			return fmt.Errorf("unsupported Midea appliance type %#x protocol v%d", device.Type, device.Protocol)
		}
		log.Printf("Discovered A1 model %s at %s (v3, device ID %d)", device.Model, device.Endpoint, device.ID)
	}
	if cfg.Token == "" || cfg.Key == "" {
		log.Print("Set the device LAN token and key in the add-on configuration to enable reads and control")
		<-ctx.Done()
		return ctx.Err()
	}
	if cfg.Model != "" {
		device.Model = cfg.Model
	}
	client, err := midea.NewClient(device, cfg.Token, cfg.Key)
	if err != nil {
		return err
	}
	service, err := supervisorMQTT(ctx, os.Getenv("SUPERVISOR_TOKEN"))
	if err != nil {
		return err
	}
	mqtt, err := connect(ctx, service)
	if err != nil {
		return err
	}
	defer mqtt.close()
	return serve(ctx, client, mqtt, discovery(cfg.Name, device.Model), time.Duration(cfg.PollInterval)*time.Second)
}

func serve(ctx context.Context, client *midea.Client, mqtt *bridge, configs map[string]fields, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	active := false
	report := func(state midea.State, err error) {
		if err != nil {
			log.Printf("Midea state unavailable: %v", err)
			if publishErr := mqtt.publish(ctx, statusTopic, []byte("offline")); publishErr != nil && ctx.Err() == nil {
				log.Printf("MQTT availability: %v", publishErr)
			}
			return
		}
		data, err := json.Marshal(state)
		if err == nil {
			err = mqtt.publish(ctx, stateTopic, data)
		}
		if err == nil {
			err = mqtt.publish(ctx, statusTopic, []byte("online"))
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("MQTT state update: %v", err)
		}
	}
	start := func() {
		err := mqtt.setup(ctx, configs)
		active = err == nil
		if err != nil && ctx.Err() == nil {
			log.Printf("MQTT setup: %v", err)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-mqtt.reconnect:
			start()
			if active {
				report(client.ReadState(ctx))
			}
		case <-ticker.C:
			if !active {
				start()
			}
			if active && mqtt.client.IsConnectionOpen() {
				report(client.ReadState(ctx))
			}
		case cmd := <-mqtt.commands:
			if !active || !mqtt.client.IsConnectionOpen() {
				continue
			}
			settings, err := setting(cmd)
			if err != nil {
				log.Print(err)
				continue
			}
			report(client.Update(ctx, settings))
		}
	}
}

func setting(cmd command) (midea.Settings, error) {
	switch cmd.topic {
	case powerTopic:
		if cmd.value != "ON" && cmd.value != "OFF" {
			break
		}
		on := cmd.value == "ON"
		return midea.Settings{Power: &on}, nil
	case humidityTopic:
		humidity, err := strconv.ParseFloat(cmd.value, 64)
		if err == nil && humidity >= midea.MinHumidity && humidity <= midea.MaxHumidity {
			whole := int(humidity)
			if float64(whole) == humidity {
				return midea.Settings{TargetHumidity: &whole}, nil
			}
		}
	}
	return midea.Settings{}, errors.New("invalid MQTT dehumidifier command")
}
