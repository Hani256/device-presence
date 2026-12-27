// Heartbeat client for device-presence.
// Connects to Wi-Fi and sends "HB <id>" over UDP every 2 seconds.
// Press the BOOT button to send "BYE <id>" and go quiet; press it again
// to come back online.

#include <Arduino.h>
#include <WiFi.h>
#include <WiFiUdp.h>

#include "config.h"

const int LED_PIN = 2;    // on-board LED on most ESP32 DevKit boards
const int BUTTON_PIN = 0; // BOOT button, reads LOW when pressed

const unsigned long HEARTBEAT_MS = 2000;
const unsigned long WIFI_RETRY_MS = 5000;
const unsigned long DEBOUNCE_MS = 50;
const unsigned long LED_ON_MS = 50;

WiFiUDP udp;
char deviceId[16];

bool active = true; // false after BYE, until the button is pressed again
unsigned long lastHeartbeat = 0;
unsigned long lastWifiTry = 0;
unsigned long ledOnSince = 0;

bool lastButtonReading = HIGH;
bool buttonState = HIGH;
unsigned long lastButtonChange = 0;

void sendMessage(const char *kind) {
  udp.beginPacket(SERVER_IP, SERVER_PORT);
  udp.printf("%s %s", kind, deviceId);
  udp.endPacket();

  digitalWrite(LED_PIN, HIGH);
  ledOnSince = millis();
  Serial.printf("sent: %s %s\n", kind, deviceId);
}

// Returns true once per press, after the button has been stable for
// DEBOUNCE_MS.
bool buttonPressed() {
  bool reading = digitalRead(BUTTON_PIN);
  if (reading != lastButtonReading) {
    lastButtonChange = millis();
    lastButtonReading = reading;
  }
  if (millis() - lastButtonChange > DEBOUNCE_MS && reading != buttonState) {
    buttonState = reading;
    return buttonState == LOW;
  }
  return false;
}

void setup() {
  Serial.begin(115200);
  pinMode(LED_PIN, OUTPUT);
  pinMode(BUTTON_PIN, INPUT_PULLUP);

  // Build a unique ID from the last three bytes of the factory MAC address,
  // read straight from eFuse so it works before Wi-Fi has started.
  uint64_t mac = ESP.getEfuseMac();
  snprintf(deviceId, sizeof(deviceId), "ESP32-%02X%02X%02X",
           (uint8_t)(mac >> 24), (uint8_t)(mac >> 32), (uint8_t)(mac >> 40));
  Serial.printf("device id: %s\n", deviceId);

  WiFi.mode(WIFI_STA);

  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);
  lastWifiTry = millis();
}

void loop() {
  unsigned long now = millis();

  // Turn the LED off again shortly after each packet.
  if (ledOnSince && now - ledOnSince > LED_ON_MS) {
    digitalWrite(LED_PIN, LOW);
    ledOnSince = 0;
  }

  // Keep Wi-Fi up without blocking the loop.
  if (WiFi.status() != WL_CONNECTED) {
    if (now - lastWifiTry > WIFI_RETRY_MS) {
      Serial.println("wifi: reconnecting");
      WiFi.disconnect();
      WiFi.begin(WIFI_SSID, WIFI_PASSWORD);
      lastWifiTry = now;
    }
    return;
  }

  if (buttonPressed()) {
    if (active) {
      sendMessage("BYE");
      active = false;
    } else {
      active = true;
      lastHeartbeat = 0; // send a heartbeat right away
    }
  }

  if (active && (lastHeartbeat == 0 || now - lastHeartbeat >= HEARTBEAT_MS)) {
    sendMessage("HB");
    lastHeartbeat = now;
  }
}