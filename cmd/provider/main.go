// Command provider runs the controllers of the Zitadel provider.
package main

import (
	"context"
	"io"
	stdlog "log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/alecthomas/kingpin/v2"
	xpcontroller "github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/gate"
	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/customresourcesgate"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"
	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/go-logr/logr"
	authv1 "k8s.io/api/authorization/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	apisCluster "github.com/didactiklabs/provider-zitadel/apis/cluster"
	apisNamespaced "github.com/didactiklabs/provider-zitadel/apis/namespaced"
	"github.com/didactiklabs/provider-zitadel/config"
	"github.com/didactiklabs/provider-zitadel/internal/clients"
	controllerCluster "github.com/didactiklabs/provider-zitadel/internal/controller/cluster"
	controllerNamespaced "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced"
	"github.com/didactiklabs/provider-zitadel/internal/features"
	"github.com/didactiklabs/provider-zitadel/internal/redact"
	"github.com/didactiklabs/provider-zitadel/internal/tfprovider"
	"github.com/didactiklabs/provider-zitadel/internal/version"
)

const (
	leaseDuration = 60 * time.Second
	renewDeadline = 50 * time.Second

	cacheSyncCheckTimeout = time.Second
)

func main() {
	var (
		app                     = kingpin.New(filepath.Base(os.Args[0]), "Crossplane provider for Zitadel").DefaultEnvars()
		debug                   = app.Flag("debug", "Run with debug logging.").Short('d').Bool()
		syncPeriod              = app.Flag("sync", "Controller manager sync period such as 300ms, 1.5h, or 2h45m").Short('s').Default("1h").Duration()
		pollInterval            = app.Flag("poll", "Poll interval controls how often an individual resource should be checked for drift.").Default("10m").Duration()
		pollJitter              = app.Flag("poll-jitter", "The poll interval of each resource varies randomly by up to this duration, so that the resources are not all checked at the same time.").Default("1m").Duration()
		pollStateMetricInterval = app.Flag("poll-state-metric", "State metric recording interval").Default("5s").Duration()
		leaderElection          = app.Flag("leader-election", "Use leader election for the controller manager. Turn it off with --no-leader-election.").Short('l').Default("true").Envar("LEADER_ELECTION").Bool()
		namespace               = app.Flag("namespace", "Namespace of the leader election lease. Defaults to the namespace of the pod.").Envar("POD_NAMESPACE").String()
		maxReconcileRate        = app.Flag("max-reconcile-rate", "The global maximum rate per second at which resources may be checked for drift from the desired state.").Default("10").Int()
		metricsBindAddress      = app.Flag("metrics-bind-address", "The address the metrics server listens on.").Default(":8080").Envar("METRICS_BIND_ADDRESS").String()
		healthBindAddress       = app.Flag("health-probe-bind-address", "The address the /healthz and /readyz probes listen on.").Default(":8081").Envar("HEALTH_PROBE_BIND_ADDRESS").String()

		enableManagementPolicies = app.Flag("enable-management-policies", "Enable support for Management Policies.").Default("true").Envar("ENABLE_MANAGEMENT_POLICIES").Bool()
	)
	ignoreRemovedFlags(app)

	kingpin.MustParse(app.Parse(os.Args[1:]))
	// The jitter goes in both directions, so with a short poll interval it could
	// reduce the pause between two checks to nothing.
	*pollJitter = min(*pollJitter, *pollInterval/2)

	log := setupLogging(*debug)
	log.Info("Starting", "version", version.Version, "sync-period", syncPeriod.String(), "poll-interval", pollInterval.String(),
		"poll-jitter", pollJitter.String(), "max-reconcile-rate", *maxReconcileRate, "leader-election", *leaderElection)

	cfg, err := ctrl.GetConfig()
	kingpin.FatalIfError(err, "Cannot get API server rest config")

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:                     newScheme(),
		LeaderElection:             *leaderElection,
		LeaderElectionID:           "crossplane-leader-election-provider-zitadel",
		LeaderElectionNamespace:    *namespace,
		LeaderElectionResourceLock: resourcelock.LeasesResourceLock,
		// The process ends when the manager stops, so the next pod does not
		// have to wait until the lease expires.
		LeaderElectionReleaseOnCancel: true,
		LeaseDuration:                 new(leaseDuration),
		RenewDeadline:                 new(renewDeadline),
		Cache: cache.Options{
			SyncPeriod: syncPeriod,
			ByObject: map[client.Object]cache.ByObject{
				&apiextensionsv1.CustomResourceDefinition{}: {
					Transform: customresourcesgate.TransformStripCRDSchema,
				},
			},
		},
		NewClient:              clients.NewKubeClient,
		Metrics:                metricsserver.Options{BindAddress: *metricsBindAddress},
		HealthProbeBindAddress: *healthBindAddress,
	})
	kingpin.FatalIfError(err, "Cannot create controller manager")
	kingpin.FatalIfError(mgr.AddHealthzCheck("ping", healthz.Ping), "Cannot add health check")
	kingpin.FatalIfError(mgr.AddReadyzCheck("caches", cachesSynced(mgr)), "Cannot add readiness check")

	metricRecorder := managed.NewMRMetricRecorder()
	stateMetrics := statemetrics.NewMRStateMetrics()
	metrics.Registry.MustRegister(metricRecorder, stateMetrics)

	flags := &feature.Flags{}
	if *enableManagementPolicies {
		flags.Enable(features.EnableBetaManagementPolicies)
	}

	sessions := tfprovider.NewSessions()
	options := func(provider *ujconfig.Provider) tjcontroller.Options {
		return tjcontroller.Options{
			Options: xpcontroller.Options{
				Logger:                  log,
				GlobalRateLimiter:       ratelimiter.NewGlobal(*maxReconcileRate),
				PollInterval:            *pollInterval,
				MaxConcurrentReconciles: *maxReconcileRate,
				Features:                flags,
				MetricOptions: &xpcontroller.MetricOptions{
					PollStateMetricInterval: *pollStateMetricInterval,
					MRMetrics:               metricRecorder,
					MRStateMetrics:          stateMetrics,
				},
			},
			Provider:              provider,
			PollJitter:            *pollJitter,
			OperationTrackerStore: tjcontroller.NewOperationStore(log),
			SetupFn:               clients.TerraformSetupBuilder(sessions),
		}
	}
	clusterOpts, namespacedOpts := options(config.GetProvider()), options(config.GetProviderNamespaced())

	ctx := ctrl.SetupSignalHandler()
	safeStart, err := canWatchCRDs(ctx, mgr.GetClient())
	kingpin.FatalIfError(err, "Cannot check the permission to watch CustomResourceDefinitions")
	if safeStart {
		crdGate := new(gate.Gate[schema.GroupVersionKind])
		clusterOpts.Gate, namespacedOpts.Gate = crdGate, crdGate
		kingpin.FatalIfError(customresourcesgate.Setup(mgr, xpcontroller.Options{
			Logger:                  log,
			Gate:                    crdGate,
			MaxConcurrentReconciles: 1,
		}), "Cannot setup CRD gate")
		kingpin.FatalIfError(controllerCluster.SetupGated(mgr, clusterOpts), "Cannot setup the controllers of the cluster-scoped resources")
		kingpin.FatalIfError(controllerNamespaced.SetupGated(mgr, namespacedOpts), "Cannot setup the controllers of the namespaced resources")
	} else {
		log.Info("The provider may not watch CustomResourceDefinitions, so it expects all of its own to be installed")
		kingpin.FatalIfError(controllerCluster.Setup(mgr, clusterOpts), "Cannot setup the controllers of the cluster-scoped resources")
		kingpin.FatalIfError(controllerNamespaced.Setup(mgr, namespacedOpts), "Cannot setup the controllers of the namespaced resources")
	}

	kingpin.FatalIfError(mgr.Start(ctx), "Cannot start controller manager")
}

// setupLogging returns the logger of the provider and configures the loggers of
// its libraries.
func setupLogging(debug bool) logging.Logger {
	zl := zap.New(zap.UseDevMode(debug))
	if debug {
		// The controller-runtime is *very* verbose even at info level, so it
		// only gets a real logger when we're running in debug mode.
		ctrl.SetLogger(zl)
	} else {
		ctrl.SetLogger(logr.Discard())
	}
	// The Terraform plugin SDK writes trace messages, which may contain
	// arguments of the resources, to the standard logger.
	stdlog.SetOutput(io.Discard)
	return redact.NewLogger(logging.NewLogrLogger(zl.WithName("provider-zitadel")))
}

// ignoreRemovedFlags accepts the flags of previous versions that have no meaning
// any more, so that a DeploymentRuntimeConfig that sets them keeps working.
func ignoreRemovedFlags(app *kingpin.Application) {
	for _, name := range []string{"terraform-version", "terraform-provider-source", "terraform-provider-version", "ess-tls-cert-dir"} {
		app.Flag(name, "Ignored, not used any more.").Hidden().String()
	}
	app.Flag("enable-external-secret-stores", "Ignored, not supported any more.").Hidden().Bool()
}

func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	kingpin.FatalIfError(clientgoscheme.AddToScheme(s), "Cannot add the Kubernetes APIs to scheme")
	kingpin.FatalIfError(apiextensionsv1.AddToScheme(s), "Cannot add CustomResourceDefinition to scheme")
	kingpin.FatalIfError(apisCluster.AddToScheme(s), "Cannot add the cluster-scoped APIs to scheme")
	kingpin.FatalIfError(apisNamespaced.AddToScheme(s), "Cannot add the namespaced APIs to scheme")
	return s
}

// cachesSynced reports whether the provider has read its resources from the API
// server.
func cachesSynced(mgr manager.Manager) healthz.Checker {
	return func(req *http.Request) error {
		ctx, cancel := context.WithTimeout(req.Context(), cacheSyncCheckTimeout)
		defer cancel()
		if !mgr.GetCache().WaitForCacheSync(ctx) {
			return errors.New("the caches are not synchronized")
		}
		return nil
	}
}

// canWatchCRDs reports whether the provider is allowed to watch the
// CustomResourceDefinitions. Crossplane grants it to providers that declare the
// SafeStart capability.
func canWatchCRDs(ctx context.Context, c client.Client) (bool, error) {
	for _, verb := range []string{"get", "list", "watch"} {
		sar := &authv1.SelfSubjectAccessReview{
			Spec: authv1.SelfSubjectAccessReviewSpec{
				ResourceAttributes: &authv1.ResourceAttributes{
					Group:    apiextensionsv1.GroupName,
					Resource: "customresourcedefinitions",
					Verb:     verb,
				},
			},
		}
		if err := c.Create(ctx, sar); err != nil {
			return false, errors.Wrapf(err, "cannot review the access for the verb %s", verb)
		}
		if !sar.Status.Allowed {
			return false, nil
		}
	}
	return true, nil
}
