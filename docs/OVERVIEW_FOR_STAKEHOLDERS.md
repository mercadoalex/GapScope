# GapScope in Plain Language

> **Who this is for:** product owners, managers, sponsors and anyone who needs to understand
> what GapScope is, why it matters and where the project stands, without technical background.
> Engineers: see [ARCHITECTURE.md](ARCHITECTURE.md).

---

## 1. The short version

**GapScope helps us find out why our AI services slow down when many people use them.**

Companies that run AI models (chatbots, assistants, text generators) pay a lot for special
chips called **GPUs**. When the service becomes slow under heavy use, the usual reaction is
"we need more GPUs." Sometimes that is true. Often the real problem is that the expensive chip
is **sitting idle, waiting for the rest of the computer to give it work**.

GapScope looks for those waiting moments and tells us **when they happened and what was
happening around them**, so we can fix the cause instead of buying more hardware by guesswork.

> **Tagline:** *The Gap Between Your GPU and Your Code.*

## 2. The problem, with an everyday analogy

Imagine a restaurant with one very fast, very expensive chef (the GPU) and a team of waiters
(the rest of the computer) who bring orders to the kitchen.

- During a busy evening, customers wait longer.
- The owner sees the delay and thinks: *"The chef is too slow. Hire more chefs."*
- But if you watch closely, the chef spends a lot of time **standing still, waiting for orders**
  because the waiters are overloaded or blocked.

Hiring more chefs would not fix that. Helping the waiters would.

Today our load-testing tool tells us **"customers waited longer at 8 pm."** It does **not** tell
us **"because the chef was waiting for the waiters."** GapScope fills that second part.

## 3. What GapScope does

1. **Watches** how the computer hands work to the GPU while a service is running or being
   load-tested. It does this without changing or restarting the service.
2. **Notes the pauses**: moments when the GPU was not being given new work, and moments when
   the computer was stuck waiting for the GPU.
3. **Matches the pauses to the test timeline**: for each phase of a load test (for example
   "light load", "medium load", "heavy load"), it reports how much time was lost to waiting.
4. **Labels the results** by which service and which GPU they came from.

The output is a short report: *in which phase, in which service, how much waiting happened.*

## 4. Why it matters

| Benefit | What it means for the business |
|---|---|
| **Better decisions about hardware** | Know whether more GPUs would help, or whether the fix is software or configuration. |
| **Lower waste** | GPUs are among the most expensive resources we run; idle time is paid-for capacity doing nothing. |
| **Faster troubleshooting** | Engineers spend less time guessing across logs and dashboards. |
| **Comparable testing** | Works alongside the standard benchmark tool the Kubernetes community uses, so results are easier to share and compare. |
| **No disruption** | It observes from the outside; the AI service does not need code changes. |

## 5. A hypothetical example

*This is an illustration, not a real result.*

A team load-tests an AI assistant at three levels of traffic. The standard test report says
response times double at the highest level. The team assumes they need more GPUs.

With GapScope, the same test also shows that during the highest-traffic phase the GPU spent
about one-seventh of the time waiting for work, and those waits line up with the service being
limited on processor time. The fix is a configuration change, not a hardware purchase.

## 6. How it fits into what we already use

```mermaid
flowchart LR
    A[Load test<br/>simulates many users] --> B[AI service<br/>on GPU servers]
    C[GapScope<br/>watches quietly] -.-> B
    A --> D[Standard report<br/>what got slower]
    C --> E[GapScope report<br/>why it got slower]
    D --> F[Engineers decide]
    E --> F
```

GapScope **adds to** the existing testing tool. It does not replace it, and it does not
generate traffic itself.

## 7. Where the project stands today

We are at an **early prototype** stage. Being clear about this matters.

| Area | Status |
|---|---|
| Idea and design | Done, documented |
| Analysis engine that turns observations into per-phase reports | **Built and tested** on simulated data |
| Simulated demo that shows the idea working | **Works** (a deliberate slowdown is detected in the right phase) |
| The part that watches a real GPU server | **Drafted, not yet run on real hardware** |
| Packaging to run across a Kubernetes cluster | **Draft** |
| Connection to the load-testing tool's reports | **Not yet built** |
| Visual report with charts | **Not yet built** |

**In plain words:** the "brain" that analyzes results works. The "eyes" that watch a real GPU
server have been designed but still need to be built and tried on real hardware.

## 8. What happens next

| Step | In plain terms | What we learn |
|---|---|---|
| 1. Prove it on a real GPU | Rent a small GPU machine in the cloud and check that GapScope really sees pauses | Does the core idea work in reality? How much does watching slow things down? |
| 2. Build the cluster version | Make it run automatically on every GPU server and label results by service | Can it run safely day to day? |
| 3. Connect to load tests | Read test timelines automatically and produce a readable report with charts | Can a non-expert read the answer? |
| 4. Go deeper | Handle several GPUs working together and more AI engines | Does it cover our real setups? |

## 9. What we need

- **Cloud GPU time** for testing. A single small GPU machine is enough at first, and it can be
  shut down when not in use to control cost. (The project owner has indicated GPU access on a
  public cloud is available.)
- **Engineer time** from someone comfortable with Linux, Go and Kubernetes.
- **Access to a realistic AI service** (for example the one already load-tested) to validate
  against.
- **A decision** on where results should live (files, dashboards, or both).

## 10. Risks, in plain language

| Risk | Plain explanation | How we handle it |
|---|---|---|
| **It might not work as hoped on real servers** | The draft has only been exercised on simulated data. | Step 1 exists to find this out early and cheaply. |
| **It slows the service slightly** | Watching has a cost. | We will measure it before recommending use, and design lighter modes. |
| **It sees only one side of the story** | It sees when the computer fails to feed the GPU, not what is inside the GPU. | We say so clearly in reports and plan to combine it with GPU-side tools. |
| **Needs powerful permissions** | To watch the system, it must run with elevated rights on the servers. | Restrict to GPU servers, document the setup, and narrow permissions as we mature. |
| **Software versions change** | GPU software updates can break what we watch. | Version checks and a compatibility list. |
| **Overlap with other tools** | Some tools already do parts of this. | Our focus is the link between load-test phases and host-side causes. We have not yet done a full survey of existing tools, so this is a first step to confirm before investing heavily. |

## 11. How we will know it is working

- It correctly flags a **deliberately introduced** slowdown in a test (the simulated version
  already does this).
- On a real GPU server, a pause we create **on purpose** is measured at roughly the expected size.
- The overhead of watching is **small and published**.
- A load test with a known cause (for example, limiting processor time) is **correctly
  explained** by the report.
- An engineer who did not build the tool can read the report and act on it.

## 12. Frequently asked questions

**Does it change or interrupt our AI service?**
No changes to the service are needed. It observes from outside. We will measure and publish
any small slowdown that watching causes.

**Is it only for one specific AI model or product?**
No. It is designed to work with any service that uses NVIDIA GPUs, including common engines
such as vLLM, SGLang and TGI.

**Does it read user questions or AI answers?**
No. It records timing and which service and GPU were involved. It does not read the content
of requests or responses.

**Does it replace the current load-testing tool?**
No. It complements it by explaining the causes behind what that tool reports.

**Can it tell us for sure that the GPU was idle?**
Not on its own. It shows that the computer did not give the GPU new work during those
moments, which is strong evidence. Confirming from inside the GPU needs additional tools,
which are part of the plan.

**Can we use it today?**
Not on real servers yet. The analysis part and a demo work now; the part that watches real
hardware is the next milestone.

**Where is the code?**
https://github.com/mercadoalex/GapScope

## 13. Glossary

| Term | Plain meaning |
|---|---|
| **GPU** | A powerful, expensive chip that does the heavy math for AI models |
| **AI inference / serving** | Running a trained AI model to answer user requests |
| **Load test** | A test that simulates many users at once to see how a service behaves |
| **Stage / phase** | One level of traffic in a load test, such as light, medium or heavy |
| **Kubernetes** | The system many companies use to run and manage services on groups of servers |
| **Pod** | One running copy of a service inside Kubernetes |
| **eBPF** | A safe way to observe what a Linux computer is doing without changing the software running on it |
| **Latency** | How long users wait for an answer |
| **Gap** | A pause where the GPU was not being given new work |
| **Prototype** | An early working version meant to test an idea, not for production use |
