// Xcode Cloud runs a workflow only on an Xcode project's scheme, so this project is here, and is nothing more. The app
// is the Go one at the repository's root: ci_scripts/ci_post_clone.sh builds it with MyGo and sends it to TestFlight.
import SwiftUI

@main
struct Placeholder: App {
    var body: some Scene {
        WindowGroup { Text("Analog Interface") }
    }
}
