import 'dart:convert';

/// Logos of the embedded landing-page demo by path (`assets/demo/logos.json`, the same marks
/// the server embeds in `internal/merchants`). Null outside that demo. While set, logo
/// widgets must not use the network: the demo has no server.
Map<String, String>? embeddedDemoLogos;

void loadEmbeddedDemoLogos(String jsonText) => embeddedDemoLogos = (jsonDecode(jsonText) as Map).cast<String, String>();
