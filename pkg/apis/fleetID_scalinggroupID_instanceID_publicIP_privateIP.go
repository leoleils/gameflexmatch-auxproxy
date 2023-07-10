package apis

type FleetIDScalingGroupIDInstanceIDPublicIPPrivateIPProjectID struct {
	FleetID string `json:"fleet_id"`
	//GatewayAddress string `json:"gateway_address"`
	ScalingGroupID string `json:"scaling_group_id"`
	InstanceID     string `json:"instance_id"`
	PublicIP       string `json:"public_ip"`
	PrivateIP      string `json:"private_ip"`
	ProjectID      string `json:"project_id"`
}

type FleetIDScalingGroupIDInstanceIDPublicIPPrivateIPProjectIDResponse struct {
	FleetIDScalingGroupIDInstanceIDPublicIPPrivateIPProjectID
}
