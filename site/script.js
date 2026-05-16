const visibleObserver = new IntersectionObserver(
  (entries) => {
    entries.forEach((entry) => {
      if (entry.isIntersecting) {
        entry.target.classList.add("is-visible");
        visibleObserver.unobserve(entry.target);
      }
    });
  },
  { threshold: 0.14 },
);

document.querySelectorAll("[data-animate]").forEach((element) => {
  visibleObserver.observe(element);
});

const statuses = [
  "lease.acquired",
  "checkpoint.before",
  "invocation.started",
  "invocation.done",
  "quality.passed",
  "state.transitioned",
];

const nodes = Array.from(document.querySelectorAll(".state-node"));
const traceStatus = document.querySelector("#traceStatus");
let activeStep = 0;

window.setInterval(() => {
  nodes.forEach((node) => node.classList.remove("active"));
  activeStep = (activeStep + 1) % nodes.length;
  nodes[activeStep].classList.add("active");
  traceStatus.textContent = statuses[activeStep];
}, 1800);

const commands = {
  test: "go test ./...",
  server: "go run ./cmd/odyssey-server -addr :8088 -store .odyssey-data",
  demo: "go run ./cmd/odyssey-novel-sim",
};

const commandText = document.querySelector("#commandText");
document.querySelectorAll(".command-tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".command-tab").forEach((item) => item.classList.remove("active"));
    tab.classList.add("active");
    commandText.textContent = commands[tab.dataset.command];
  });
});
