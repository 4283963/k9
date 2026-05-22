package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type PointCloudData struct {
	AGVID     string    `json:"agvId"`
	Timestamp int64     `json:"timestamp"`
	Points    []Point3D `json:"points"`
}

type Point3D struct {
	X         float32 `json:"x"`
	Y         float32 `json:"y"`
	Z         float32 `json:"z"`
	Intensity float32 `json:"intensity"`
}

type Config struct {
	MQTTBroker   string
	MQTTTopic    string
	StreamerURL  string
	ClientID     string
}

var config Config

func loadConfig() {
	config = Config{
		MQTTBroker:  getEnv("MQTT_BROKER", "tcp://localhost:1883"),
		MQTTTopic:   getEnv("MQTT_TOPIC", "agv/+/pointcloud"),
		StreamerURL: getEnv("STREAMER_URL", "http://localhost:8080/api/pointcloud"),
		ClientID:    getEnv("CLIENT_ID", "go-mqtt-gateway"),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func parsePointCloudBinary(data []byte) ([]Point3D, error) {
	if len(data)%16 != 0 {
		return nil, fmt.Errorf("invalid data length: %d, must be multiple of 16", len(data))
	}

	numPoints := len(data) / 16
	points := make([]Point3D, 0, numPoints)

	for i := 0; i < len(data); i += 16 {
		x := binary.LittleEndian.Uint32(data[i : i+4])
		y := binary.LittleEndian.Uint32(data[i+4 : i+8])
		z := binary.LittleEndian.Uint32(data[i+8 : i+12])
		intensity := binary.LittleEndian.Uint32(data[i+12 : i+16])

		points = append(points, Point3D{
			X:         float32(math.Float32frombits(x)),
			Y:         float32(math.Float32frombits(y)),
			Z:         float32(math.Float32frombits(z)),
			Intensity: float32(math.Float32frombits(intensity)),
		})
	}

	return points, nil
}

var messageHandler mqtt.MessageHandler = func(client mqtt.Client, msg mqtt.Message) {
	topicParts := strings.Split(msg.Topic(), "/")
	if len(topicParts) < 2 {
		log.Printf("Invalid topic format: %s", msg.Topic())
		return
	}
	agvID := topicParts[1]

	points, err := parsePointCloudBinary(msg.Payload())
	if err != nil {
		log.Printf("Failed to parse point cloud from AGV %s: %v", agvID, err)
		return
	}

	pointCloud := PointCloudData{
		AGVID:     agvID,
		Timestamp: time.Now().UnixNano() / int64(time.Millisecond),
		Points:    points,
	}

	if err := sendToStreamer(pointCloud); err != nil {
		log.Printf("Failed to send to streamer: %v", err)
	}

	log.Printf("Received %d points from AGV %s", len(points), agvID)
}

func sendToStreamer(data PointCloudData) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal point cloud: %w", err)
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	req, err := http.NewRequest("POST", config.StreamerURL, strings.NewReader(string(jsonData)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("streamer returned status: %d", resp.StatusCode)
	}

	return nil
}

func main() {
	loadConfig()

	log.Println("==========================================")
	log.Println("  Go MQTT Gateway")
	log.Println("==========================================")
	log.Printf("MQTT Broker: %s", config.MQTTBroker)
	log.Printf("MQTT Topic: %s", config.MQTTTopic)
	log.Printf("Streamer URL: %s", config.StreamerURL)
	log.Println("==========================================")

	opts := mqtt.NewClientOptions()
	opts.AddBroker(config.MQTTBroker)
	opts.SetClientID(config.ClientID)
	opts.SetAutoReconnect(true)
	opts.SetConnectionLostHandler(func(c mqtt.Client, err error) {
		log.Printf("Connection lost: %v", err)
	})
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		log.Println("Connected to MQTT broker")
		if token := c.Subscribe(config.MQTTTopic, 1, messageHandler); token.Wait() && token.Error() != nil {
			log.Fatalf("Failed to subscribe: %v", token.Error())
		}
		log.Printf("Subscribed to topic: %s", config.MQTTTopic)
	})

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatalf("Failed to connect to MQTT broker: %v", token.Error())
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.Println("Shutting down...")
	client.Disconnect(250)
	log.Println("Gateway stopped")
}
