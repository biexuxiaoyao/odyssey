import { useMemo } from 'react';
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  useNodesState,
  useEdgesState,
  MarkerType,
} from '@xyflow/react';
import type { Node as FlowNode, Edge as FlowEdge } from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import type { WorkflowGraph as WorkflowGraphType, WorkflowProgress, WorkflowItem } from '@/types/odyssey';

const nodeTypeColors: Record<string, string> = {
  pending: '#344047',
  running: '#46d98a',
  completed: '#46d98a',
  failed: '#f06d5f',
  blocked: '#f1b24b',
  canceled: '#a9b2ae',
};

export function WorkflowGraphView({
  workflow,
  graph,
  progress,
}: {
  workflow: WorkflowItem;
  graph: WorkflowGraphType | null;
  progress: WorkflowProgress | null;
}) {
  const taskStatuses: Record<string, string> = {};
  if (progress) {
    // Future: derive individual task status from workflow progress
  }

  const { nodes: initialNodes, edges: initialEdges } = useMemo(() => {
    if (!graph) return { nodes: [], edges: [] };

    const taskIds = new Set<string>();
    graph.edges.forEach((e) => {
      taskIds.add(e.fromTaskId);
      taskIds.add(e.toTaskId);
    });
    workflow.rootTaskIds.forEach((id) => taskIds.add(id));

    const taskList = Array.from(taskIds);
    const flowNodes: FlowNode[] = taskList.map((id, i) => ({
      id,
      type: 'default',
      position: { x: 200 * (i % 3), y: 120 * Math.floor(i / 3) },
      data: {
        label: id.length > 16 ? id.slice(0, 8) + '…' + id.slice(-4) : id,
      },
      style: {
        background: '#171c20',
        border: `1px solid ${nodeTypeColors[taskStatuses[id] || 'pending']}`,
        color: '#efe7d4',
        borderRadius: 7,
        padding: '8px 12px',
        fontFamily: 'ui-monospace, monospace',
        fontSize: 11,
        minWidth: 120,
      },
    }));

    const flowEdges: FlowEdge[] = graph.edges.map((e, i) => ({
      id: e.id || `edge-${i}`,
      source: e.fromTaskId,
      target: e.toTaskId,
      label: edgeTypeLabel(e.type),
      animated: true,
      style: { stroke: '#46d98a', strokeWidth: 1.5 },
      markerEnd: { type: MarkerType.ArrowClosed, color: '#46d98a' },
      labelStyle: { fill: '#a9b2ae', fontSize: 10, fontWeight: 600 },
    }));

    return { nodes: flowNodes, edges: flowEdges };
  }, [graph, workflow, taskStatuses]);

  const [nodes, , onNodesChange] = useNodesState(initialNodes);
  const [flowEdges, , onEdgesChange] = useEdgesState(initialEdges);

  return (
    <div style={{ height: 400, border: '1px solid #344047', borderRadius: 7, overflow: 'hidden' }}>
      <ReactFlow
        nodes={nodes}
        edges={flowEdges}
        onNodesChange={onNodesChange}
        onEdgesChange={onEdgesChange}
        fitView
        minZoom={0.3}
        maxZoom={2}
      >
        <Background color="#2d3941" gap={20} />
        <Controls
          style={{
            background: '#171c20',
            border: '1px solid #344047',
            borderRadius: 6,
          }}
        />
        <MiniMap
          style={{
            background: '#111417',
            border: '1px solid #344047',
            borderRadius: 6,
          }}
          nodeColor={(n) => nodeTypeColors[taskStatuses[n.id] || 'pending']}
          maskColor="rgba(13,17,20,0.7)"
        />
      </ReactFlow>
    </div>
  );
}

function edgeTypeLabel(type: string): string {
  switch (type) {
    case 'depends_on': return '⏳';
    case 'produces_for': return '📦';
    case 'review_blocks': return '🔍';
    case 'fallback_to': return '↩';
    default: return type;
  }
}