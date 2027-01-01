// Crash guard: installs an alternate signal stack and fatal signal handlers so
// that a fault inside the stripped game library reports PC / fault address
// instead of silently killing the process.
#pragma once

namespace bds {
void install_crash_guard();
} // namespace bds
