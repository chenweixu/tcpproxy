package handshake

import (
	"fmt"
	"log"
	"time"
)

func VerifyHandshakeClient(handshakeData []byte) bool {
	// 检查是否包含'OK'字符串（不要求严格等于，因为可能有额外的字节）
	return len(handshakeData) >= 2 && string(handshakeData[:2]) == "OK"
}

// VerifyHandshakeServer 验证握手包
func VerifyHandshakeServer(handshakeData []byte) bool {
	// 从握手包中解析接收到的值
	var receivedValue float64
	_, err := fmt.Sscanf(string(handshakeData), "%f", &receivedValue)
	if err != nil {
		return false
	}

	// 通过反向计算获取发送端的原始时间戳：(value / 5.7) - 88888
	originalTimestamp := int64((receivedValue / 5.7) - 88888)

	// 计算当前时间戳
	currentTime := time.Now().Unix()

	// 检查时间戳差值是否在20秒内
	diffTime := currentTime - originalTimestamp
	if diffTime > 20 || diffTime < -20 {
		log.Printf("Invalid handshake timestamp diff: %d s", diffTime)
		return false
	}

	return true
}

// GenerateHandshake 生成握手包
func GenerateHandshake() []byte {
	timestamp := time.Now().Unix()
	value := float64(timestamp+88888) * 5.7
	return fmt.Appendf(nil, "%.10f", value)
}
