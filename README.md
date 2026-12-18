# Midea Dehumidifier for Home Assistant

Control a Midea A1 dehumidifier over the v3 LAN protocol. The app uses the [Go SDK](https://github.com/jpillora/midea-dehumidifier-go-sdk). Home Assistant discovers a dehumidifier with on/off, target humidity and current humidity, plus humidity, temperature and tank-full entities through Mosquitto. Measurements depend on what the unit reports.

## Install

1. Start the Mosquitto app and enable discovery in Home Assistant's MQTT integration with the default `homeassistant` discovery prefix.
2. In **Settings → Apps → App store → Repositories**, add `https://github.com/jpillora/midea-dehumidifier-homeassistant-addon`, then install **Midea Dehumidifier**. Supervisor builds it for aarch64 or amd64.
3. In the app's **Configuration**, enter the appliance IPv4 address, then start the app. Without credentials, the app runs discovery only. The log shows the model, device ID and endpoint it found.
4. Enter the device's LAN `token` (128 hexadecimal characters) and `key` (64 hexadecimal characters) in the app's Configuration, save, and restart it. Use the device LAN credentials, separate from your SmartHome login. Once connected, look for `humidifier.midea_dehumidifier` and the accompanying measurements in Home Assistant.

The [midea-local CLI](https://github.com/midea-lan/midea-local#command-line-tool) can fetch the LAN credentials using your own SmartHome account. In a private directory, configure the CLI for that account and run `midealocal discover --host DEVICE_IP`. It saves the authenticated device's token and key in `midea-devices.json`. Keep that file and the CLI account configuration private. Once provisioned, the add-on talks to the dehumidifier and the MQTT broker on your LAN.

Use `device_id` and `model` overrides if authenticated TCP reaches the unit across a subnet and UDP discovery does not. Each app installation handles one appliance.

## Development

```sh
cd midea_dehumidifier
go test -race ./...
go vet ./...
docker build .
```
