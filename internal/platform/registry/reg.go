package registry

import "time"


type Instance struct {
	// ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port string `json:"port"`

	Status        string    `json:"status"`   // healthy/unhealthy
	LastHeartbeat time.Time `json:"last_heartbeat"`
}

func NewInstance(name, host, port string) *Instance {
	return &Instance{
		Name:          name,
		Host:          host,
		Port:          port,
		Status:        "healthy",
		LastHeartbeat: time.Now(),
	}
}