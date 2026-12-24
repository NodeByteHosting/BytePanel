"use client";
import { SchedulesPanel } from "../components/schedules-panel";
import { useServer } from "../components/server-context";

const SchedulesTab = () => {
  const { server } = useServer();
  return <SchedulesPanel serverId={server.id} />;
};

export default SchedulesTab;
