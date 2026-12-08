package managed

// StateSchemaVersion is also queried from the built runner by release tooling.
// Schema40 retains explicit recovery continuation ownership, checkpoints and parent attribution.
// Schema39 retains explicit read-only recovery observations and exact checkpoint ancestry.
// Schema38 retains coordinated anchor recovery, exact source history and child creators.
// Schema37 fences Stop/lifecycle intents bound to current-context readiness.
// Schema36 retains separate current-context readiness without rewriting old observations.
// Schema35 retains repeated member replacements without erasing prior generations.
// Schema34 fences replacement-bound Stop intent and historical generation selection.
// Schema33 fences read-only readiness observations of completed replacements.
// Schema32 fences explicit retained-pier replacement intent and dispatch.
// Schema31 fences explicit stopped-member retirement and absence evidence.
// Schema30 fences separate read-only observations of retained Stop exits.
// Schema29 fences initial graceful member Stop intent and exit evidence.
// Schema28 fences historical read-only member readiness attempts.
// Schema27 fences initial member launch intent and workspace/container evidence.
// Schema26 introduced storage claims; schema25 retains initial anchor Start.
// Migration adds empty project tables while preserving legacy bodies and replay
// receipts. Opening the store does not create or adopt any runtime resources.
// Schema41 fences distinct private-chain project ownership and shared reservations.
// Schema42 fences private workspace ownership and interrupted directory setup.
// Schema43 retains gateway initialization and separately attributed workspace/gateway observations.
// Schema44 retains the initial private member launch and refuses implicit retry.
// Schema45 binds captured first-boot pier identities to version2 member launches.
// Schema46 retains first-boot capture before later running observation.
// Schema47 permits empty project network reservations; older runners must refuse them.
// Schema48 fences application policy and its revisioned authoring history.
// Schema49 fences the default-closed desk-creation gate and policy v2.
// Schema50 retains typed desk intents and append-only effect receipts.
// Schema51 retains source workflow settings and their authoring history.
// Schema52 retains canonical synchronization baselines for source alerts.
// Schema53 binds staged commit reviews and verified source ownership to desk receipts.
// Schema54 retains reviewed activation/publication and caller-supplied release checks.
// Schema55 records explicit source ownership adoption without a Clay mutation.
// Schema56 binds receiver installation to an immutable publisher/review and receipt.
// Schema57 binds frontend artifacts, source checks and session cleanup to upload receipts.
// Schema58 retains ship URL choices and history bound to each pier incarnation.
// Schema59 fences configurable container limits and immutable per-container contracts.
// Schema60 retains interrupted-stop reconciliation receipts and pre-signal
// process bindings. Earlier readers must refuse rather than ignore resolution.
// Schema61 retains immutable Grubbery app phase journals and namespace leases.
// Opening never dispatches; older writers must refuse the new format.
// Schema62 fences app plan/journal2, native-readable version values and known
// pre-effect refusal. Legacy plan1 receipts stay read-only and byte-preserved.
// Schema63 retains separate immutable app runtime recovery receipts and exact
// per-operation heads; original plan/event/lease bytes remain unchanged.
// Schema64 fences immutable recording-job intents bound to the original Start
// actor, revision, runtime and created container. Opening dispatches nothing.
// Schema65 fences canonical retention policy and incident-pin audit history;
// older managers must refuse rather than ignore recording storage controls.
// Schema66 fences per-ship immutable runtimes from older managers. Historical
// rows and signed receipts retain their original bytes; omitted profile fields
// continue to mean the fixed official Vere 4.6 artifact.
// Schema67 fences older writers from local runtime manifests and explicit
// stopped-ship runtime transition history. Existing rows remain unchanged.
// Schema68 fences evidence-bound offline maintenance recovery journals and RAM
// limits above 16 GiB. Historical rows/operation bodies are not rewritten.
// Schema69 fences manifest-backed project storage and operations from old
// managers, which cannot preserve their resource ownership on downgrade.
const StateSchemaVersion = 69
