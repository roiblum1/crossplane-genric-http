package main

import (
	"flag"
	"os"

	"github.com/crossplane/crossplane-runtime/pkg/logging"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/company/provider-generic/apis/managedresource/v1alpha1"
	"github.com/company/provider-generic/internal/config"
	"github.com/company/provider-generic/internal/controller"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
}

func main() {
	var (
		metricsAddr          string
		enableLeaderElection bool
		probeAddr            string
		configPath           string
		configMapName        string
		configMapNamespace   string
	)

	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.StringVar(&configPath, "config-path", "/etc/provider-config/config.yaml",
		"Path to the resource configuration file")
	flag.StringVar(&configMapName, "config-configmap", "provider-generic-config",
		"Name of the ConfigMap containing resource configuration")
	flag.StringVar(&configMapNamespace, "config-namespace", "crossplane-system",
		"Namespace of the ConfigMap containing resource configuration")

	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	// Load initial configuration
	var cfg *config.ResourceConfig
	var err error

	// Try to load from file first
	if _, err := os.Stat(configPath); err == nil {
		setupLog.Info("Loading configuration from file", "path", configPath)
		cfg, err = config.LoadConfig(configPath)
		if err != nil {
			setupLog.Error(err, "unable to load config from file, will use ConfigMap")
			cfg = &config.ResourceConfig{Resources: make(map[string]config.ResourceSchema)}
		}
	} else {
		setupLog.Info("Config file not found, will use ConfigMap", "path", configPath)
		cfg = &config.ResourceConfig{Resources: make(map[string]config.ResourceSchema)}
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:           scheme,
		LeaderElection:   enableLeaderElection,
		LeaderElectionID: "provider-generic-leader-election",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	// Setup controller
	log := logging.NewLogrLogger(ctrl.Log.WithName("controllers").WithName("ManagedResource"))
	if err = controller.Setup(mgr, log, cfg, configMapName, configMapNamespace); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "ManagedResource")
		os.Exit(1)
	}

	// Add health checks
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
