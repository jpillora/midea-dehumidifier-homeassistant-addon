package main

import (
	"testing"

	"github.com/jpillora/midea-dehumidifier-go-sdk/pkg/midea"
)

func TestDehumidifierDiscovery(t *testing.T) {
	config := discovery("Dehumidifier", "00000Q11")
	control := config["homeassistant/humidifier/midea_dehumidifier/control/config"]
	if len(config) != 4 || control["device_class"] != "dehumidifier" ||
		control["command_topic"] != powerTopic || control["target_humidity_command_topic"] != humidityTopic ||
		control["min_humidity"] != midea.MinHumidity || control["max_humidity"] != midea.MaxHumidity {
		t.Fatalf("invalid humidity controls: %v", control)
	}
	for topic, entity := range config {
		if entity["availability_topic"] != statusTopic || entity["state_topic"] != stateTopic {
			t.Fatalf("missing device topics: %s", topic)
		}
	}
}

func TestMQTTSettings(t *testing.T) {
	settings, err := setting(command{powerTopic, "OFF"})
	if err != nil || settings.Power == nil || *settings.Power {
		t.Fatalf("got %#v, %v for OFF", settings, err)
	}
	settings, err = setting(command{humidityTopic, "45.0"})
	if err != nil || settings.TargetHumidity == nil || *settings.TargetHumidity != 45 {
		t.Fatalf("got %#v, %v for 45.0%%", settings, err)
	}
	for _, cmd := range []command{{powerTopic, "toggle"}, {humidityTopic, "NaN"}, {humidityTopic, "86"}, {humidityTopic, "45.5"}} {
		if _, err := setting(cmd); err == nil {
			t.Fatalf("accepted invalid command %#v", cmd)
		}
	}
}
