import { useEffect } from "react";
import { Events } from "@wailsio/runtime";
import {
  LogEvent,
  QueueStateEvent,
  RepoPair,
  TaskProgressEvent,
} from "../../bindings/duogit/internal/domain/models";
import {
  SyncLog,
  SyncQueueState,
  SyncRepoUpdated,
  SyncTaskUpdated,
} from "../../bindings/events";

/**
 * Subscribes to real-time Stage B repo enrichment events pushed from Go.
 * Wails v3 eventcreate already instantiates registered event payloads; avoid double
 * createFrom() calls because $Create.Nullable only guards against null, not undefined.
 */
export function useRepoUpdatedEvent(onUpdate: (pair: RepoPair) => void) {
  useEffect(() => {
    const cancel = Events.On(SyncRepoUpdated, (event: { data: RepoPair }) => {
      if (event?.data) {
        onUpdate(
          event.data instanceof RepoPair
            ? event.data
            : RepoPair.createFrom(event.data),
        );
      }
    });
    return () => {
      cancel();
    };
  }, [onUpdate]);
}

/**
 * Subscribes to real-time sync task progress updates pushed from Go.
 */
export function useTaskUpdatedEvent(
  onUpdate: (ev: TaskProgressEvent) => void,
) {
  useEffect(() => {
    const cancel = Events.On(
      SyncTaskUpdated,
      (event: { data: TaskProgressEvent }) => {
        if (event?.data) {
          onUpdate(
            event.data instanceof TaskProgressEvent
              ? event.data
              : TaskProgressEvent.createFrom(event.data),
          );
        }
      },
    );
    return () => {
      cancel();
    };
  }, [onUpdate]);
}

/**
 * Subscribes to real-time streaming git & syncer log lines pushed from Go.
 */
export function useLogEvent(onLog: (entry: LogEvent) => void) {
  useEffect(() => {
    const cancel = Events.On(SyncLog, (event: { data: LogEvent }) => {
      if (event?.data) {
        onLog(
          event.data instanceof LogEvent
            ? event.data
            : LogEvent.createFrom(event.data),
        );
      }
    });
    return () => {
      cancel();
    };
  }, [onLog]);
}

/**
 * Subscribes to global queue pause/running/pending state events pushed from Go.
 */
export function useQueueStateEvent(
  onUpdate: (state: QueueStateEvent) => void,
) {
  useEffect(() => {
    const cancel = Events.On(
      SyncQueueState,
      (event: { data: QueueStateEvent }) => {
        if (event?.data) {
          onUpdate(
            event.data instanceof QueueStateEvent
              ? event.data
              : QueueStateEvent.createFrom(event.data),
          );
        }
      },
    );
    return () => {
      cancel();
    };
  }, [onUpdate]);
}
