import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;

// Java 17+. Use your JSON library for arbitrary subjects, bodies or attachments.
class Send {
    static String required(String name) {
        var value = System.getenv(name);
        if (value == null || value.isBlank()) throw new IllegalArgumentException("Missing " + name);
        return value;
    }

    // The two interpolated values in this example are plain, unquoted mailboxes.
    static String address(String name) {
        var value = required(name);
        if (value.chars().anyMatch(c -> c < 32 || c == '"' || c == '\\')) {
            throw new IllegalArgumentException("Invalid mailbox in " + name);
        }
        return value;
    }

    public static void main(String[] args) throws Exception {
        var payload = """
            {"from":"%s","to":["%s"],"subject":"Hello","text":"MailHelm"}
            """.formatted(address("MAILHELM_FROM"), address("MAILHELM_TO"));
        var url = URI.create(required("MAILHELM_URL")).resolve("/api/v1/send");
        var request = HttpRequest.newBuilder(url)
            .timeout(Duration.ofSeconds(30))
            .header("Content-Type", "application/json")
            .header("Authorization", "Bearer " + required("MAILHELM_API_KEY"))
            .header("Idempotency-Key", required("MAILHELM_IDEMPOTENCY_KEY"))
            .POST(HttpRequest.BodyPublishers.ofString(payload))
            .build();
        var response = HttpClient.newHttpClient().send(request, HttpResponse.BodyHandlers.ofString());
        if (response.statusCode() != 202) {
            throw new IllegalStateException("HTTP " + response.statusCode() + ": " + response.body());
        }
        System.out.println(response.body());
    }
}
