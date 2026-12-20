# HA Voice Guard

A small Go proxy for Home Assistant voice pipelines that use an OpenAI-compatible
chat completions server. It checks selected tool calls, resolves common light
and timer requests, and uses the model for spoken responses. It has no HA
credentials and never dispatches device actions itself.

This is an experimental English-language integration. It expects Assist-style
tool names, the English static inventory and an assistant context message.
Model servers and HA integrations format those differently. Inspect the
schemas in an isolated test before connecting a home.

## Run locally

Use Go 1.25 or newer. Start a chat completions server on port 8080 first.

```sh
go test ./...
go vet ./...
go build -o ha-voice-guard .
UPSTREAM=http://127.0.0.1:8080 LISTEN=127.0.0.1:8090 ./ha-voice-guard
```

In another terminal, check readiness and try a request without tools.

```sh
curl -fsS http://127.0.0.1:8090/healthz
curl -fsS http://127.0.0.1:8090/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"system","content":"[ha-voice-guard]"},{"role":"user","content":"What is 17 times 23?"}]}'
```

Replace `local` with the model alias your server accepts. Health checks only
test the proxy. The second request also needs the upstream model.

## Kubernetes rollouts

The [Kubernetes example](deploy/kubernetes.yaml) runs two replicas behind
a ClusterIP service. Build the included Dockerfile, publish the image to
your registry and replace the placeholder image and `UPSTREAM` in the example.
Keep the service on a trusted network. The example does not create an ingress.

```sh
kubectl apply --dry-run=server -f deploy/kubernetes.yaml
kubectl apply -f deploy/kubernetes.yaml
kubectl rollout status deployment/ha-voice-guard
```

The kubelet waits five seconds before sending the stop signal so a terminating
pod can still serve requests while ingress routes update. This delay counts
toward the 30-second termination grace period. It adds no per-request wait.
Use a cluster that supports the native `preStop.sleep` hook. The scratch image
has no shell. Tune the delay if endpoint changes take longer in your cluster.

Existing pods only gain the hook after replacement. When upgrading from a
deployment without it, keep the old pods available until traffic has moved
to ready replacements. To verify the next rollout, send read-only requests
through the normal HA route before, during and after a rolling restart.
Compare answers with HA's tool results and check ingress logs or counters
for new 502s and 504s. The readiness check alone does not exercise that path.

## Connect a test agent

1. Set the test agent's OpenAI base URL to the proxy's `/v1` URL. Use a host
   reachable from HA. For separate containers, use a private network and set
   `LISTEN=:8090` and `UPSTREAM=http://model:8080` explicitly. Pass a bare
   origin without a path. The proxy forwards the request path.
2. Use `prompt.txt` as a starting point. The marker `[ha-voice-guard]` opts
   in to processing. Assist live-context and broadcast tools also activate
   processing. Other traffic can pass through unchanged. The marker is a
   routing hint, never an authorization check.
3. For optional thermostat reads, replace the example entity ID in
   `targets.jinja` with explicitly selected, exposed climate entities. Append
   the block on a new line at the end of the integration's assistant context
   injection template. The message must start with
   `# Contextual information to assist with the following user request.`
   The snapshot must be one line. Test the rendered template before enabling it.
4. Compare current readings and setpoints with HA. Test proposals using mock
   tools before permitting writes. Keep HA's exposure and permission controls
   in place. To roll back, remove the template block and restore the old URL.

The included `personality.txt` is embedded at build time. Rebuild after
editing it. Short task-specific instructions also live in `speech.go`.

## Conversation history

The guard uses only the history HA includes in the current request. It does
not keep a transcript, share memory across devices or require a database.
Enable recent conversation history in the agent and keep complete tool
rounds. Up to four recent turns can link local forecast days or named
thermostat reads. Temperatures always come from the current HA snapshot.

After asking whether a specific light is on, a user can ask to dim it or
turn it off. This shortcut requires the immediately preceding user question,
a matching single live-context lookup, a result confirming the same light,
and an unambiguous entry in the current inventory. Ambiguous pronoun requests
handled by this shortcut prompt for clarification. Test against your own
agent's inventory and tool-result format before enabling controls.

## Local forecasts

If the agent offers `get_weather_forecast` with a required `range` enum,
the guard can propose a direct local lookup for questions like “What's
the forecast for tomorrow?” A follow-up such as “What about Monday?”
can reuse the preceding local forecast context when HA includes the tool
call and matching result in its history. Questions with explicit locations
or other options continue through the model. The model generates the
spoken answer from the returned weather data.

## Testing and privacy

The normal tests use local fixtures. Optional model replays require a
private timer-capable chat request on stdin. Never commit a captured request.
It may contain the entire household inventory. Use a local model with
synthetic entities matching `corpus_test.go`. Run one replay per process.

```sh
go test -c -o guard.test
VOICE_REPLAY=1 MODEL_URL=http://127.0.0.1:8080 ./guard.test -test.run '^TestVoiceCorpus$' < /private/request.json
```

The replay calls only the model. It checks selected response facts, tool
names, arguments and suppressed actions. It does not evaluate audio quality,
tone or real-world tool execution.

The service has no inbound authentication. Keep it private. The upstream can
receive authorization headers, prompts, device names and tool results. Use
only a trusted server. The checks cover specific request shapes and cannot
enforce permissions for arbitrary tools. Never rely on this proxy as the
sole control for sensitive actions.

## Voice variety

Each process shuffles small sets of writing directions for social replies,
jokes, supportive responses and device reports. It uses each direction once
per cycle and avoids a repeat at the cycle boundary. Different replicas
shuffle independently. A model can still choose similar words, especially
when confirming identical facts.

Only the speech-generation pass receives these directions. The model gets
no tools on that pass. Exact answers, errors, forecast summaries and short
thermostat follow-ups keep their constrained prompts. No extra model call,
stored chat history or response cache is needed.

For comparisons, replay the same questions in randomized order and alternate
the baseline and candidate on the same upstream. Count repeated first two
words after normalizing case and punctuation, and count identical replies
separately. Review facts, tone and topic relevance alongside median and p95
latency. Check tool arguments independently with the isolated corpus.

## Completed projects in conversation

A short statement such as “I made a calendar” can describe an accomplishment even when it mentions a tool keyword. The guard routes selected single-clause reports through conversational speech without offering tools. Mixed requests and explicit commands still go through the normal intent checks. The model writes the reply.
