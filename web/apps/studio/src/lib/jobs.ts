import type { Job } from "../types";
import { api } from "./api";

export type JobWatcher = {
  promise: Promise<Job>;
  cancel: () => void;
};

export function watchJob(jobID: string, onProgress?: (job: Job) => void): JobWatcher {
  let canceled = false;
  let timer: number | undefined;
  let eventSource: EventSource | undefined;

  const promise = new Promise<Job>((resolve, reject) => {
    const finish = (job: Job) => {
      if (canceled) return;
      onProgress?.(job);
      if (job.status === "succeeded") {
        cleanup();
        resolve(job);
      } else if (job.status === "failed" || job.status === "canceled") {
        cleanup();
        reject(new Error(job.error || (job.status === "canceled" ? "任务已取消" : "任务执行失败")));
      }
    };

    const poll = async () => {
      if (canceled) return;
      try {
        const job = await api.get<Job>(`/api/v1/jobs/${jobID}`);
        finish(job);
        if (job.status === "queued" || job.status === "running") {
          timer = window.setTimeout(poll, 900);
        }
      } catch (error) {
        cleanup();
        reject(error);
      }
    };

    const cleanup = () => {
      if (timer) window.clearTimeout(timer);
      eventSource?.close();
    };

    try {
      const token = localStorage.getItem("starpage.studio.accessToken");
      if (token && typeof EventSource !== "undefined") {
        const base = import.meta.env.VITE_API_BASE_URL ?? window.location.origin;
        eventSource = new EventSource(
          `${String(base).replace(/\/$/, "")}/api/v1/jobs/${jobID}/events?token=${encodeURIComponent(token)}`,
        );
        let received = false;
        eventSource.addEventListener("progress", (event) => {
          received = true;
          const job = JSON.parse((event as MessageEvent).data) as Job;
          onProgress?.(job);
          if (job.status === "failed" || job.status === "canceled") finish(job);
        });
        eventSource.addEventListener("done", (event) => {
          received = true;
          finish(JSON.parse((event as MessageEvent).data) as Job);
        });
        eventSource.onerror = () => {
          eventSource?.close();
          eventSource = undefined;
          if (!received) void poll();
        };
        timer = window.setTimeout(() => {
          if (!received) {
            eventSource?.close();
            eventSource = undefined;
            void poll();
          }
        }, 1600);
      } else {
        void poll();
      }
    } catch {
      void poll();
    }
  });

  return {
    promise,
    cancel: () => {
      canceled = true;
      if (timer) window.clearTimeout(timer);
      eventSource?.close();
    },
  };
}
