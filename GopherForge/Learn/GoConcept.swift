import Foundation

/// The concept vocabulary shared by the compiler, the idiom coach, the course
/// and the review scheduler.
///
/// Everything that can produce evidence about a learner speaks these tags, so a
/// mistake found by the compiler and a mistake found by a lesson land in the
/// same review queue instead of two parallel taxonomies.
enum GoConcept {
    static let varsUnused = "vars.unused"
    static let shortDeclaration = "vars.short-declaration"
    static let unusedImport = "modules.unused-import"
    static let undefinedSymbol = "packages.undefined"
    static let importPath = "modules.import-path"
    static let missingReturn = "functions.missing-return"
    static let typeAssignment = "types.assignment"

    static let sliceCapacity = "slices.capacity"
    static let sliceBounds = "slices.bounds"
    static let sliceAliasing = "slices.aliasing"
    static let mapZeroValue = "maps.zero-value"
    static let stringRunes = "strings.runes"

    static let methodSet = "interfaces.method-set"
    static let nilInterface = "interfaces.nil"
    static let smallInterface = "interfaces.size"

    static let explicitErrorCheck = "errors.explicit-check"
    static let errorWrapping = "errors.wrapping"
    static let errorSentinel = "errors.sentinel"
    static let deferCleanup = "errors.defer"

    static let deadlock = "concurrency.deadlock"
    static let channelClose = "concurrency.channel-close"
    static let selectBranch = "concurrency.select"
    static let contextCancel = "context.cancel"
    static let contextFirstParameter = "context.first-parameter"
    static let goroutineLeak = "concurrency.goroutine-leak"
    static let waitGroup = "concurrency.waitgroup"

    static let constants = "types.constants"
    static let switchNoFallthrough = "control.switch"
    static let conversion = "types.conversion"
    static let mapOrder = "maps.order"
    static let stringsBuilder = "strings.builder"
    static let typeAssertion = "types.assertion"
    static let embedding = "types.embedding"
    static let customError = "errors.custom"
    static let panicIsNotAnError = "errors.panic"
    static let packageInit = "packages.init"
    static let mutex = "concurrency.mutex"
    static let stdlibTime = "stdlib.time"
    static let stdlibSort = "stdlib.sort"

    static let stdlibIO = "stdlib.io"
    static let stdlibHTTP = "stdlib.http"
    static let stdlibJSON = "stdlib.json"
    static let stdlibTesting = "stdlib.testing"
    static let stdlibImage = "stdlib.image"

    static let structLiteral = "types.struct-literal"
    static let pointerReceiver = "types.pointer"
    static let closure = "functions.closure"
    static let rangeOverFunc = "range-over-func"
    static let genericMethod = "generic-method"
    static let typeParameter = "generics.type-parameter"
    static let constraint = "generics.constraint"
    static let genericsOveruse = "generics.overuse"
    static let channelDirection = "concurrency.channel-direction"
    static let stdlibStrconv = "stdlib.strconv"
    static let namedResults = "functions.named-results"
    static let makeVsNew = "builtin.make-new"
    static let arrays = "types.array"
    static let mapCommaOK = "maps.comma-ok"
    static let stringer = "fmt.stringer"
    static let emptyInterface = "interfaces.empty"
    static let bufferedChannel = "concurrency.buffered"
    static let rangeOverChannel = "concurrency.range-channel"
    static let selectDefault = "concurrency.select-default"
    static let syncOnce = "concurrency.once"
    static let functionValue = "functions.value"
    static let runtimeGC = "runtime.gc"
    static let runtimeAllocation = "runtime.allocation"
    static let runtimeScheduler = "runtime.scheduler"
    static let runtimeProfiling = "runtime.profiling"
    static let serviceCapacity = "services.capacity"
    static let serviceRedis = "services.redis"
    static let serviceGin = "services.gin"
    static let architectureBoundaries = "architecture.boundaries"
    static let architectureDesign = "architecture.design"
    static let toolingGit = "tooling.git"
    static let toolingGo = "tooling.go-tools"
    static let toolingNetworking = "tooling.networking"
    static let toolingLinux = "tooling.linux"
    static let toolingBash = "tooling.bash"
    static let toolingContainers = "tooling.containers"
    static let toolingKubernetes = "tooling.kubernetes"

    /// Each new environment topic has its own review evidence.
    static let devopsLessonTags: Set<String> = ["devops.delivery-loop", "devops.safe-cli", "devops.reconciliation", "devops.delivery-artifacts", "devops.slo-burn", "devops.incident-recovery", "devops.iam-boundaries", "devops.iac-state", "devops.network-evidence"]

    /// Readings of the dedicated Gin, blockchain, security, game-development and
    /// SQLite courses. Each is its own review concept, like the DevOps readings.
    /// The Kubernetes course: readings whose practice is a verified lab
    /// transcript in the DevOps terminal's simulated cluster, not a Go program.
    static let kubernetesCourseTags: Set<String> = [
        "k8s.architecture",
        "k8s.kubectl-contexts",
        "k8s.objects-yaml",
        "k8s.pods",
        "k8s.labels-selectors",
        "k8s.declarative-apply",
        "k8s.deployments-replicasets",
        "k8s.rolling-updates",
        "k8s.probes",
        "k8s.resources-qos",
        "k8s.scheduling",
        "k8s.statefulsets-daemonsets",
        "k8s.jobs-cronjobs",
        "k8s.services",
        "k8s.service-types",
        "k8s.dns",
        "k8s.ingress",
        "k8s.network-policies",
        "k8s.traffic-debugging",
        "k8s.configmaps",
        "k8s.secrets",
        "k8s.volumes-pvc",
        "k8s.namespaces-quotas",
        "k8s.rbac",
        "k8s.debugging-pods",
        "k8s.autoscaling",
        "k8s.node-failures",
        "k8s.kustomize-helm",
        "k8s.client-go",
        "k8s.production-checklist",
    ]

    static let specializedCourseTags: Set<String> = [
        "gin.first-service", "gin.path-parameters", "gin.query-and-forms", "gin.route-groups",
        "gin.json-responses", "gin.binding-sources", "gin.custom-validators", "gin.middleware-basics",
        "gin.file-uploads", "gin.html-templates", "gin.not-found-and-methods",
        "gin.auth-middleware", "gin.cors", "gin.rate-limiting", "gin.request-logging",
        "gin.timeouts-cancellation", "gin.streaming-sse", "gin.metrics-health", "gin.conditional-requests",
        "gin.project-layout", "gin.handler-dependencies", "gin.crud-resource", "gin.pagination-filtering",
        "gin.problem-details", "gin.idempotency-keys", "gin.optimistic-concurrency", "gin.api-tests",
        "gin.config-startup",
        "gin.context-fallback", "gin.patch-merge", "gin.safe-filters", "gin.batched-includes",
        "gin.response-cache", "gin.streaming-import", "gin.streaming-export", "gin.async-jobs",
        "gin.webhook-receiver",
        "gin.upstream-clients", "gin.retries-breakers", "gin.compression", "gin.downloads-ranges",
        "gin.content-negotiation", "gin.api-versioning", "gin.contract-drift", "gin.admin-listener",
        "gin.release-builds", "gin.rolling-deploys",
        "blockchain.hash-chains", "blockchain.merkle-proofs", "blockchain.signatures",
        "blockchain.addresses-checksums", "blockchain.accounts-utxo", "blockchain.rlp-encoding",
        "blockchain.proof-of-work", "blockchain.fork-choice",
        "blockchain.eip1559-fees", "blockchain.raw-transactions", "blockchain.receipts-logs",
        "blockchain.message-signing", "blockchain.rpc-providers",
        "security.sql-injection", "security.xss-templates", "security.csrf-protection",
        "security.session-cookies", "security.path-traversal", "security.command-injection",
        "security.open-redirects", "security.http-headers",
        "security.secrets-redaction", "security.constant-time", "security.aead-encryption",
        "security.password-storage", "security.token-design", "security.fuzzing-parsers",
        "security.supply-chain",
        "gamedev.fixed-timestep", "gamedev.ebitengine-structure", "gamedev.vectors-movement",
        "gamedev.input-actions", "gamedev.state-machines", "gamedev.entity-components",
        "gamedev.collisions", "gamedev.spatial-hash",
        "gamedev.tilemaps-camera", "gamedev.pathfinding", "gamedev.procedural-generation",
        "gamedev.tweening-animation", "gamedev.save-games", "gamedev.authoritative-server",
        "gamedev.client-prediction", "gamedev.frame-budget",
        "sqlite.first-database", "sqlite.drivers-dsn", "sqlite.memory-pool", "sqlite.type-affinity",
        "sqlite.rowid-keys", "sqlite.nulls-time", "sqlite.foreign-keys",
        "sqlite.transactions-returning", "sqlite.upsert", "sqlite.wal-busy", "sqlite.begin-immediate",
        "sqlite.json-functions", "sqlite.window-ctes", "sqlite.query-plans",
        "sqlite.migrations-user-version", "sqlite.fts5-search", "sqlite.backups-maintenance",
        "sqlite.testing-temp-databases", "sqlite.notes-repository",
        "drones.architecture", "drones.mavlink-frames", "drones.telemetry-streams", "drones.coordinates",
        "drones.ground-station", "drones.telemetry-noise",
        "drones.pid-altitude", "drones.cascaded-control", "drones.complementary-filter", "drones.kalman-filter",
        "drones.loop-timing", "drones.motor-mixing", "drones.flight-modes",
        "drones.waypoint-missions", "drones.geofencing", "drones.failsafes", "drones.path-planning",
        "drones.fleets", "drones.simulation-testing",
        "drones.rangefinders", "drones.reactive-avoidance", "drones.potential-fields", "drones.gap-following", "drones.inspection-orbit",
        "drones.occupancy-grid", "drones.configuration-space", "drones.behaviour-trees", "drones.precision-landing", "drones.gps-denied",
        "drones.radio-link", "drones.flight-logs", "drones.energy-planning", "drones.preflight-checks", "drones.remote-id",
        "drones.strategic-deconfliction", "drones.fleet-backend", "drones.property-testing", "drones.incident-analysis",
    ]

    static let environmentLessonTags: Set<String> = [
        "modules.identity-versions",
        "modules.version-graph",
        "modules.checksums-private",
        "modules.workspace-replace",
        "modules.vendor-embed",
        "modules.parallel-tests",
        "modules.benchmark-load",
        "modules.profiles-contention",
        "modules.build-capacity",
        "modules.tools-toolchain",
        "modules.fuzz-vulnerability",
        "modules.startup-ownership",
        "datastores.mongo-client",
        "datastores.mongo-indexes",
        "datastores.mongo-atomic",
        "datastores.mongo-transactions",
        "datastores.mongo-cursors",
        "datastores.mongo-load",
        "datastores.redis-client",
        "datastores.redis-cache",
        "datastores.redis-pipeline",
        "datastores.redis-coordination",
        "datastores.redis-streams",
        "datastores.redis-load",
    ]

    /// Specific design concepts keep a Strategy mistake from unlocking or
    /// weakening every other behavioral pattern before it has been learned.
    static let designLessonTags: Set<String> = [
        "architecture.simple-monolith",
        "architecture.layered",
        "architecture.modular-monolith",
        "architecture.clean-onion",
        "architecture.vertical-slice",
        "architecture.ddd",
        "architecture.cqrs",
        "architecture.event-sourcing",
        "architecture.event-driven",
        "architecture.microservices",
        "architecture.soa",
        "architecture.bff",
        "architecture.serverless",
        "architecture.pipes-filters",
        "architecture.microkernel",
        "architecture.web-queue-worker",
        "clean.names",
        "clean.interfaces",
        "clean.errors",
        "clean.ownership",
        "clean.configuration",
        "clean.table-tests",
        "clean.refactoring",
        "clean.solid",
        "patterns.factory-method",
        "patterns.abstract-factory",
        "patterns.builder",
        "patterns.prototype",
        "patterns.singleton",
        "patterns.adapter",
        "patterns.bridge",
        "patterns.composite",
        "patterns.decorator",
        "patterns.facade",
        "patterns.flyweight",
        "patterns.proxy",
        "patterns.strategy",
        "patterns.command",
        "patterns.chain",
        "patterns.iterator",
        "patterns.mediator",
        "patterns.memento",
        "patterns.observer",
        "patterns.state",
        "patterns.template-method",
        "patterns.visitor",
        "patterns.interpreter",
        "patterns.worker-pool",
        "patterns.fan-in",
        "patterns.cancellation",
        "patterns.actor-owner",
        "patterns.retry",
        "patterns.circuit-breaker",
    ]

    /// Every tag the product knows, used to validate course content and to
    /// keep the review scheduler from inventing categories at runtime.
    static let curriculumExpansionTags: Set<String> = [
        "stdlib.json-v2-contracts", "stdlib.json-presence", "stdlib.json-input-policy",
        "concurrency.waitgroup-go", "concurrency.synctest", "concurrency.errgroup",
        "sql.pool-lifetime", "sql.rows-and-context", "sql.transaction-owner",
        "sql.isolation-and-locks", "sql.retry-and-idempotency",
        "ai.go-workflow", "ai.repository-guidance", "ai.verify-generated-go", "ai.trust-boundaries",
    ]

    static let all: Set<String> = Set([
        varsUnused, shortDeclaration, unusedImport, undefinedSymbol, importPath,
        missingReturn, typeAssignment, sliceCapacity, sliceBounds, sliceAliasing,
        mapZeroValue, stringRunes, methodSet, nilInterface, smallInterface,
        explicitErrorCheck, errorWrapping, errorSentinel, deferCleanup,
        deadlock, channelClose, selectBranch, contextCancel, contextFirstParameter,
        goroutineLeak, waitGroup, stdlibIO, stdlibHTTP, stdlibJSON, stdlibTesting,
        constants, switchNoFallthrough, conversion, mapOrder, stringsBuilder,
        typeAssertion, embedding, customError, panicIsNotAnError, packageInit,
        mutex, stdlibTime, stdlibSort, stdlibImage,
        structLiteral, pointerReceiver, closure,
        typeParameter, constraint, genericsOveruse,
        channelDirection, stdlibStrconv,
        rangeOverFunc, genericMethod,
        namedResults, makeVsNew, arrays, mapCommaOK, stringer, emptyInterface,
        bufferedChannel, rangeOverChannel, selectDefault,
        syncOnce, functionValue,
        runtimeGC, runtimeAllocation, runtimeScheduler, runtimeProfiling,
        serviceCapacity, serviceRedis, serviceGin, architectureBoundaries,
        architectureDesign, toolingGit, toolingGo, toolingNetworking, toolingLinux, toolingBash, toolingContainers, toolingKubernetes,
        "stdlib.borrowed-buffers", "runtime.pool-ownership",
    ]).union(designLessonTags).union(environmentLessonTags).union(curriculumExpansionTags).union(InterviewCurriculumExpansion.lessonIDs).union(devopsLessonTags).union(specializedCourseTags).union(kubernetesCourseTags)
}
