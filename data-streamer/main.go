package main

import (
	"encoding/binary"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/fab-digital-twin/data-streamer/pointcloud"
	"github.com/gorilla/websocket"
)

const (
	MsgTypePointCloud  = 1
	MsgTypeAGVStatus   = 2
	MsgTypeHeartbeat   = 3
	MsgTypeAlarm       = 4
	MsgTypeHeaderSize  = 8
	MaxPointCloudSize  = 100000
)

type PointCloudData struct {
	AGVID     string                `json:"agvId"`
	Timestamp int64                 `json:"timestamp"`
	Points    []pointcloud.Point3D  `json:"points"`
}

type AGVStatus struct {
	AGVID      string  `json:"agvId"`
	X          float32 `json:"x"`
	Y          float32 `json:"y"`
	Z          float32 `json:"z"`
	Heading    float32 `json:"heading"`
	Speed      float32 `json:"speed"`
	LastUpdate int64   `json:"lastUpdate"`
}

type Client struct {
	conn          *websocket.Conn
	send          chan []byte
	useBinary     bool
}

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
		ReadBufferSize:  1024,
		WriteBufferSize: 1024 * 1024 * 4,
	}

	clients     = make(map[*Client]bool)
	clientsLock sync.RWMutex

	agvStatuses     = make(map[string]*AGVStatus)
	agvStatusesLock sync.RWMutex

	geofences     = make(map[string]pointcloud.Geofence)
	geofencesLock sync.RWMutex

	filterConfig = pointcloud.DefaultFilterConfig()

	pointCloudBufferPool = sync.Pool{
		New: func() interface{} {
			return make([]byte, MaxPointCloudSize*16+64)
		},
	}
)

func main() {
	port := getEnv("PORT", "8080")

	log.Println("==========================================")
	log.Println("  Data Streamer Service (Binary Protocol)")
	log.Println("==========================================")
	log.Printf("WebSocket Server on port: %s", port)
	log.Println("==========================================")

	http.HandleFunc("/ws", handleWebSocket)
	http.HandleFunc("/api/pointcloud", handlePointCloud)
	http.HandleFunc("/api/agv/status", handleAGVStatus)
	http.HandleFunc("/api/agv/status/update", handleAGVStatusUpdate)
	http.HandleFunc("/api/geofence", handleGeofence)
	http.HandleFunc("/api/geofence/", handleGeofenceByID)
	http.HandleFunc("/health", handleHealth)

	go broadcastAGVStatus()
	go cleanupIdleClients()

	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	useBinary := r.URL.Query().Get("binary") == "true"

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection: %v", err)
		return
	}

	client := &Client{
		conn:      conn,
		send:      make(chan []byte, 256),
		useBinary: useBinary,
	}

	clientsLock.Lock()
	clients[client] = true
	clientsLock.Unlock()

	log.Printf("New client connected. Total clients: %d, Binary: %v", len(clients), useBinary)

	go clientWriter(client)

	go func() {
		heartbeatTicker := time.NewTicker(5 * time.Second)
		defer heartbeatTicker.Stop()

		for range heartbeatTicker.C {
			heartbeatMsg := buildHeartbeatMessage()
			select {
			case client.send <- heartbeatMsg:
			default:
				return
			}
		}
	}()

	defer func() {
		clientsLock.Lock()
		delete(clients, client)
		clientsLock.Unlock()
		close(client.send)
		conn.Close()
		log.Printf("Client disconnected. Total clients: %d", len(clients))
	}()

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

func clientWriter(client *Client) {
	for msg := range client.send {
		client.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		var err error
		if client.useBinary {
			err = client.conn.WriteMessage(websocket.BinaryMessage, msg)
		} else {
			err = client.conn.WriteMessage(websocket.TextMessage, msg)
		}
		if err != nil {
			return
		}
	}
}

func handlePointCloud(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var data PointCloudData
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	filteredPoints := pointcloud.FilterPoints(data.Points, filterConfig)

	if len(filteredPoints) > 0 {
		agvStatusesLock.RLock()
		if status, exists := agvStatuses[data.AGVID]; exists {
			filteredPoints = pointcloud.Translate(filteredPoints, status.X, status.Y, status.Z)
			filteredPoints = pointcloud.RotateY(filteredPoints, status.Heading)
		}
		agvStatusesLock.RUnlock()
	}

	filteredData := PointCloudData{
		AGVID:     data.AGVID,
		Timestamp: data.Timestamp,
		Points:    filteredPoints,
	}

	geofencesLock.RLock()
	fences := make([]pointcloud.Geofence, 0, len(geofences))
	for _, fence := range geofences {
		fences = append(fences, fence)
	}
	geofencesLock.RUnlock()

	intrusions := pointcloud.DetectIntrusion(filteredPoints, fences, data.AGVID)
	for _, intrusion := range intrusions {
		broadcastAlarm(intrusion)
	}

	broadcastPointCloud(filteredData)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"originalPoints": len(data.Points),
		"filteredPoints": len(filteredPoints),
	})
}

func handleAGVStatus(w http.ResponseWriter, r *http.Request) {
	agvStatusesLock.RLock()
	defer agvStatusesLock.RUnlock()

	statuses := make([]*AGVStatus, 0, len(agvStatuses))
	for _, status := range agvStatuses {
		statuses = append(statuses, status)
	}

	json.NewEncoder(w).Encode(statuses)
}

func handleAGVStatusUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var status AGVStatus
	if err := json.NewDecoder(r.Body).Decode(&status); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	status.LastUpdate = time.Now().UnixNano() / int64(time.Millisecond)

	agvStatusesLock.Lock()
	agvStatuses[status.AGVID] = &status
	agvStatusesLock.Unlock()

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "healthy",
		"clients":   len(clients),
		"agvs":      len(agvStatuses),
		"geofences": len(geofences),
	})
}

func handleGeofence(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		geofencesLock.RLock()
		fences := make([]pointcloud.Geofence, 0, len(geofences))
		for _, fence := range geofences {
			fences = append(fences, fence)
		}
		geofencesLock.RUnlock()
		json.NewEncoder(w).Encode(fences)

	case http.MethodPost:
		var fence pointcloud.Geofence
		if err := json.NewDecoder(r.Body).Decode(&fence); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if fence.ID == "" {
			fence.ID = "fence_" + time.Now().Format("20060102150405")
		}

		geofencesLock.Lock()
		geofences[fence.ID] = fence
		geofencesLock.Unlock()

		log.Printf("Geofence added: %s (ID: %s)", fence.Name, fence.ID)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(fence)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleGeofenceByID(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Path[len("/api/geofence/"):]

	if len(id) == 0 {
		http.Error(w, "Fence ID required", http.StatusBadRequest)
		return
	}

	geofencesLock.RLock()
	fence, exists := geofences[id]
	geofencesLock.RUnlock()

	if !exists {
		http.Error(w, "Geofence not found", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		json.NewEncoder(w).Encode(fence)

	case http.MethodDelete:
		geofencesLock.Lock()
		delete(geofences, id)
		geofencesLock.Unlock()
		log.Printf("Geofence deleted: %s (ID: %s)", fence.Name, id)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	case http.MethodPut:
		var update struct {
			Enabled *bool `json:"enabled,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		geofencesLock.Lock()
		if update.Enabled != nil {
			fence.Enabled = *update.Enabled
		}
		geofences[id] = fence
		geofencesLock.Unlock()

		log.Printf("Geofence updated: %s (ID: %s, Enabled: %v)", fence.Name, id, fence.Enabled)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(fence)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func broadcastPointCloud(data PointCloudData) {
	clientsLock.RLock()
	defer clientsLock.RUnlock()

	if len(clients) == 0 {
		return
	}

	binaryMsg := buildPointCloudBinaryMessage(data)
	jsonMsg := buildPointCloudJSONMessage(data)

	for client := range clients {
		var msg []byte
		if client.useBinary {
			msg = binaryMsg
		} else {
			msg = jsonMsg
		}

		select {
		case client.send <- msg:
		default:
			log.Printf("Client buffer full, dropping message")
		}
	}
}

func broadcastAlarm(intrusion pointcloud.IntrusionResult) {
	clientsLock.RLock()
	defer clientsLock.RUnlock()

	if len(clients) == 0 {
		return
	}

	log.Printf("ALARM: AGV %s intruded into fence %s (ID: %s) with %d points",
		intrusion.AGVID, intrusion.FenceName, intrusion.FenceID, intrusion.PointCount)

	binaryMsg := buildAlarmBinaryMessage(intrusion)
	jsonMsg := buildAlarmJSONMessage(intrusion)

	for client := range clients {
		var msg []byte
		if client.useBinary {
			msg = binaryMsg
		} else {
			msg = jsonMsg
		}

		select {
		case client.send <- msg:
		default:
			log.Printf("Client buffer full, dropping alarm message")
		}
	}
}

func buildPointCloudBinaryMessage(data PointCloudData) []byte {
	agvIDBytes := []byte(data.AGVID)
	agvIDLen := len(agvIDBytes)
	numPoints := len(data.Points)

	msgSize := MsgTypeHeaderSize + 4 + agvIDLen + 8 + numPoints*16

	buf := pointCloudBufferPool.Get().([]byte)
	if len(buf) < msgSize {
		buf = make([]byte, msgSize)
	}
	defer pointCloudBufferPool.Put(buf[:cap(buf)])

	msg := buf[:msgSize]

	binary.LittleEndian.PutUint32(msg[0:4], uint32(MsgTypePointCloud))
	binary.LittleEndian.PutUint32(msg[4:8], uint32(msgSize))

	binary.LittleEndian.PutUint32(msg[8:12], uint32(agvIDLen))
	copy(msg[12:12+agvIDLen], agvIDBytes)

	offset := 12 + agvIDLen
	binary.LittleEndian.PutUint64(msg[offset:offset+8], uint64(data.Timestamp))
	offset += 8
	binary.LittleEndian.PutUint32(msg[offset:offset+4], uint32(numPoints))
	offset += 4

	for i, p := range data.Points {
		base := offset + i*16
		binary.LittleEndian.PutUint32(msg[base:base+4], math.Float32bits(p.X))
		binary.LittleEndian.PutUint32(msg[base+4:base+8], math.Float32bits(p.Y))
		binary.LittleEndian.PutUint32(msg[base+8:base+12], math.Float32bits(p.Z))
		binary.LittleEndian.PutUint32(msg[base+12:base+16], math.Float32bits(p.Intensity))
	}

	result := make([]byte, msgSize)
	copy(result, msg)
	return result
}

func buildPointCloudJSONMessage(data PointCloudData) []byte {
	msg := map[string]interface{}{
		"type": "pointcloud",
		"data": data,
	}
	jsonData, _ := json.Marshal(msg)
	return jsonData
}

func broadcastAGVStatus() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		agvStatusesLock.RLock()
		if len(agvStatuses) == 0 {
			agvStatusesLock.RUnlock()
			continue
		}

		statuses := make([]*AGVStatus, 0, len(agvStatuses))
		for _, status := range agvStatuses {
			statuses = append(statuses, status)
		}
		agvStatusesLock.RUnlock()

		clientsLock.RLock()
		if len(clients) == 0 {
			clientsLock.RUnlock()
			continue
		}

		binaryMsg := buildAGVStatusBinaryMessage(statuses)
		jsonMsg := buildAGVStatusJSONMessage(statuses)

		for client := range clients {
			var msg []byte
			if client.useBinary {
				msg = binaryMsg
			} else {
				msg = jsonMsg
			}

			select {
			case client.send <- msg:
			default:
			}
		}
		clientsLock.RUnlock()
	}
}

func buildAGVStatusBinaryMessage(statuses []*AGVStatus) []byte {
	numAGVs := len(statuses)
	msgSize := MsgTypeHeaderSize + 4 + numAGVs*(4+32+4*5+8)

	buf := make([]byte, msgSize)

	binary.LittleEndian.PutUint32(buf[0:4], uint32(MsgTypeAGVStatus))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(msgSize))

	binary.LittleEndian.PutUint32(buf[8:12], uint32(numAGVs))
	offset := 12

	for _, s := range statuses {
		agvIDBytes := []byte(s.AGVID)
		agvIDLen := len(agvIDBytes)

		binary.LittleEndian.PutUint32(buf[offset:offset+4], uint32(agvIDLen))
		offset += 4
		copy(buf[offset:offset+agvIDLen], agvIDBytes)
		offset += agvIDLen

		binary.LittleEndian.PutUint32(buf[offset:offset+4], math.Float32bits(s.X))
		offset += 4
		binary.LittleEndian.PutUint32(buf[offset:offset+4], math.Float32bits(s.Y))
		offset += 4
		binary.LittleEndian.PutUint32(buf[offset:offset+4], math.Float32bits(s.Z))
		offset += 4
		binary.LittleEndian.PutUint32(buf[offset:offset+4], math.Float32bits(s.Heading))
		offset += 4
		binary.LittleEndian.PutUint32(buf[offset:offset+4], math.Float32bits(s.Speed))
		offset += 4
		binary.LittleEndian.PutUint64(buf[offset:offset+8], uint64(s.LastUpdate))
		offset += 8
	}

	return buf
}

func buildAGVStatusJSONMessage(statuses []*AGVStatus) []byte {
	msg := map[string]interface{}{
		"type": "agvStatus",
		"data": statuses,
	}
	jsonData, _ := json.Marshal(msg)
	return jsonData
}

func buildHeartbeatMessage() []byte {
	buf := make([]byte, MsgTypeHeaderSize+8)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(MsgTypeHeartbeat))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(MsgTypeHeaderSize+8))
	binary.LittleEndian.PutUint64(buf[8:16], uint64(time.Now().UnixMilli()))
	return buf
}

func buildAlarmBinaryMessage(intrusion pointcloud.IntrusionResult) []byte {
	fenceIDBytes := []byte(intrusion.FenceID)
	fenceIDLen := len(fenceIDBytes)
	fenceNameBytes := []byte(intrusion.FenceName)
	fenceNameLen := len(fenceNameBytes)
	agvIDBytes := []byte(intrusion.AGVID)
	agvIDLen := len(agvIDBytes)

	msgSize := MsgTypeHeaderSize + 4 + fenceIDLen + 4 + fenceNameLen + 4 + agvIDLen + 4 + 8

	buf := make([]byte, msgSize)

	binary.LittleEndian.PutUint32(buf[0:4], uint32(MsgTypeAlarm))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(msgSize))

	offset := MsgTypeHeaderSize

	binary.LittleEndian.PutUint32(buf[offset:offset+4], uint32(fenceIDLen))
	offset += 4
	copy(buf[offset:offset+fenceIDLen], fenceIDBytes)
	offset += fenceIDLen

	binary.LittleEndian.PutUint32(buf[offset:offset+4], uint32(fenceNameLen))
	offset += 4
	copy(buf[offset:offset+fenceNameLen], fenceNameBytes)
	offset += fenceNameLen

	binary.LittleEndian.PutUint32(buf[offset:offset+4], uint32(agvIDLen))
	offset += 4
	copy(buf[offset:offset+agvIDLen], agvIDBytes)
	offset += agvIDLen

	binary.LittleEndian.PutUint32(buf[offset:offset+4], uint32(intrusion.PointCount))
	offset += 4
	binary.LittleEndian.PutUint64(buf[offset:offset+8], uint64(time.Now().UnixMilli()))

	return buf
}

func buildAlarmJSONMessage(intrusion pointcloud.IntrusionResult) []byte {
	msg := map[string]interface{}{
		"type": "alarm",
		"data": intrusion,
	}
	jsonData, _ := json.Marshal(msg)
	return jsonData
}

func cleanupIdleClients() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		log.Printf("Active clients: %d", len(clients))
	}
}
