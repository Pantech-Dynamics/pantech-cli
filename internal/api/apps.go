package api

// App is a one-click app from the catalogue: an open-source application
// installed on a new VM at its first boot.
type App struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Licence     struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"licence"`
	MinPlanSlug string `json:"min_plan_slug"`
	Minimums    struct {
		VCPU     int `json:"vcpu"`
		MemoryMB int `json:"memory_mb"`
		DiskGB   int `json:"disk_gb"`
	} `json:"minimums"`
	ImageSlug          string    `json:"image_slug"`
	Ports              []AppPort `json:"ports"`
	AdminMode          string    `json:"admin_mode"`
	AdminEmailRequired bool      `json:"admin_email_required"`
	DomainSupported    bool      `json:"domain_supported"`
	InstallMinutes     int       `json:"install_minutes"`
	DocsURL            string    `json:"docs_url"`
	ProjectURL         string    `json:"project_url"`
}

type AppPort struct {
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"`
	Purpose   string `json:"purpose"`
	AdminPage bool   `json:"admin_page"`
}

// InstanceApp is the app installed on one VM, and how to reach it.
type InstanceApp struct {
	InstanceID        string  `json:"instance_id"`
	AppSlug           string  `json:"app_slug"`
	AppName           string  `json:"app_name"`
	AppVersion        string  `json:"app_version"`
	AdminMode         string  `json:"admin_mode"`
	AdminUsername     *string `json:"admin_username"`
	AdminEmail        *string `json:"admin_email"`
	Domain            *string `json:"domain"`
	URL               *string `json:"url"`
	PasswordAvailable bool    `json:"password_available"`
	PasswordShown     bool    `json:"password_shown"`
	AdminAccessCIDR   *string `json:"admin_access_cidr"`
	AdminOpen         bool    `json:"admin_open"`
	FirewallManaged   bool    `json:"firewall_managed"`
	PublicIPState     string  `json:"public_ip_state"`
	Ports             []struct {
		Port    int    `json:"port"`
		Purpose string `json:"purpose"`
		Source  string `json:"source"`
	} `json:"ports"`
	InstallMinutes int     `json:"install_minutes"`
	DocsURL        *string `json:"docs_url"`
	InstanceState  *string `json:"instance_state"`
	// VPC only (nil or empty outside one): the subnet, whether it already
	// admits every rule the app needs, those rules, and the rules Pantech
	// added at the customer's request.
	SubnetID            *string                 `json:"subnet_id"`
	SubnetAccess        *string                 `json:"subnet_access"`
	RequiredSubnetRules []InstanceAppSubnetRule `json:"required_subnet_rules"`
	AddedSubnetRuleIDs  []string                `json:"added_subnet_rule_ids"`
}

// InstanceAppSubnetRule is an ingress rule an app in a VPC subnet needs on
// its subnet. A subnet rule admits traffic to every server in the subnet.
type InstanceAppSubnetRule struct {
	// A suggested free rule number; nil when the subnet already admits it.
	Number    *int   `json:"number"`
	Direction string `json:"direction"`
	Protocol  string `json:"protocol"`
	PortStart int    `json:"port_start"`
	PortEnd   int    `json:"port_end"`
	Source    string `json:"source"`
	Action    string `json:"action"`
	Purpose   string `json:"purpose"`
	Present   bool   `json:"present"`
}

// AppCredentials is a preseeded app's generated administrator password,
// returned once and deleted as it is returned.
type AppCredentials struct {
	Username *string `json:"username"`
	Password string  `json:"password"`
	URL      *string `json:"url"`
}
