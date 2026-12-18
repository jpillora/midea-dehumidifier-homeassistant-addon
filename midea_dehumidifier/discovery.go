package main

import (
	"maps"

	"github.com/jpillora/midea-dehumidifier-go-sdk/pkg/midea"
)

const (
	baseTopic     = "midea-dehumidifier"
	statusTopic   = baseTopic + "/status"
	stateTopic    = baseTopic + "/state"
	powerTopic    = baseTopic + "/set/power"
	humidityTopic = baseTopic + "/set/humidity"
	repository    = "https://github.com/jpillora/midea-dehumidifier-homeassistant-addon"
)

type fields map[string]any

func discovery(name, model string) map[string]fields {
	common := fields{
		"device":             fields{"identifiers": []string{"midea_dehumidifier"}, "manufacturer": "Midea", "name": name, "model": model},
		"origin":             fields{"name": "Midea Dehumidifier", "sw_version": version, "support_url": repository},
		"availability_topic": statusTopic, "state_topic": stateTopic, "qos": 1,
	}
	configs := make(map[string]fields)
	add := func(domain, key string, config fields) {
		maps.Copy(config, common)
		config["unique_id"] = "midea_dehumidifier_" + key
		config["default_entity_id"] = domain + ".midea_dehumidifier_" + key
		if key == "control" {
			config["default_entity_id"] = "humidifier.midea_dehumidifier"
		}
		configs["homeassistant/"+domain+"/midea_dehumidifier/"+key+"/config"] = config
	}
	add("humidifier", "control", fields{
		"name": nil, "device_class": "dehumidifier", "command_topic": powerTopic,
		"state_value_template": "{{ 'ON' if value_json.power else 'OFF' }}",
		"min_humidity":         midea.MinHumidity, "max_humidity": midea.MaxHumidity,
		"target_humidity_command_topic": humidityTopic, "target_humidity_state_topic": stateTopic,
		"target_humidity_state_template": "{{ value_json.target_humidity }}",
		"current_humidity_topic":         stateTopic, "current_humidity_template": "{{ value_json.humidity }}",
	})
	for _, sensor := range []struct{ key, name, unit string }{
		{"humidity", "Humidity", "%"},
		{"temperature", "Temperature", "°C"},
	} {
		add("sensor", sensor.key, fields{
			"name": sensor.name, "device_class": sensor.key, "unit_of_measurement": sensor.unit,
			"state_class": "measurement", "value_template": "{{ value_json." + sensor.key + " }}",
		})
	}
	add("binary_sensor", "tank_full", fields{
		"name": "Tank full", "device_class": "problem", "entity_category": "diagnostic",
		"value_template": "{{ 'None' if value_json.tank_full is none else ('ON' if value_json.tank_full else 'OFF') }}",
	})
	return configs
}
