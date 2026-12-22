// Build integration fixture only; this is not an agent.
const LISTENER_CONFIG: &str = include_str!(env!("NIDHOGG_LISTENER_CONFIG"));

fn main() {
    println!("Build fixture: {} configuration bytes", LISTENER_CONFIG.len());
}
