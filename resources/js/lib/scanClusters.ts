import type { ScanResultCard } from '@/types/mpoko';

export const MIN_WORKER_SPACING_PX = 54;
export const CLUSTER_SPLIT_MAX_ZOOM = 15;

export interface ProjectedScanWorker {
    result: ScanResultCard;
    rankIndex: number;
    x: number;
    y: number;
}

export interface ScanMapCluster {
    id: string;
    leader: ScanResultCard;
    members: ScanResultCard[];
    hiddenCount: number;
    lat: number;
    lng: number;
    anchorX: number;
    anchorY: number;
}

interface ClusterBuilder {
    leader: ScanResultCard;
    anchorX: number;
    anchorY: number;
    entries: ProjectedScanWorker[];
}

function comparePriority(a: ProjectedScanWorker, b: ProjectedScanWorker, selectedWorkerId: number | null): number {
    if (selectedWorkerId !== null) {
        const aSelected = a.result.worker_id === selectedWorkerId;
        const bSelected = b.result.worker_id === selectedWorkerId;
        if (aSelected !== bSelected) {
            return aSelected ? -1 : 1;
        }
    }

    return a.rankIndex - b.rankIndex;
}

export function buildScanClusters(
    items: ProjectedScanWorker[],
    selectedWorkerId: number | null,
    minSpacingPx: number = MIN_WORKER_SPACING_PX,
): ScanMapCluster[] {
    const prioritized = [...items].sort((a, b) => comparePriority(a, b, selectedWorkerId));
    const minDistSq = minSpacingPx > 0 ? minSpacingPx * minSpacingPx : 0;
    const builders: ClusterBuilder[] = [];

    for (const item of prioritized) {
        let nearestCluster: ClusterBuilder | null = null;
        let nearestDistSq = minDistSq;

        for (const cluster of builders) {
            const dx = cluster.anchorX - item.x;
            const dy = cluster.anchorY - item.y;
            const distSq = dx * dx + dy * dy;

            if (distSq < nearestDistSq) {
                nearestDistSq = distSq;
                nearestCluster = cluster;
            }
        }

        if (nearestCluster !== null) {
            nearestCluster.entries.push(item);
        } else {
            builders.push({
                leader: item.result,
                anchorX: item.x,
                anchorY: item.y,
                entries: [item],
            });
        }
    }

    return builders.map((cluster) => {
        const members = cluster.entries.sort((a, b) => a.rankIndex - b.rankIndex).map((entry) => entry.result);

        return {
            id: members.map((member) => member.worker_id).join('-'),
            leader: cluster.leader,
            members,
            hiddenCount: members.length - 1,
            lat: cluster.leader.zone_lat,
            lng: cluster.leader.zone_lng,
            anchorX: cluster.anchorX,
            anchorY: cluster.anchorY,
        };
    });
}

export function willClusterSplitAtZoom(
    members: ScanResultCard[],
    targetZoom: number,
    projectAtZoom: (lat: number, lng: number, zoom: number) => { x: number; y: number },
    minSpacingPx: number = MIN_WORKER_SPACING_PX,
): boolean {
    if (members.length <= 1) {
        return false;
    }

    const projected: ProjectedScanWorker[] = members.map((result, rankIndex) => {
        const point = projectAtZoom(result.zone_lat, result.zone_lng, targetZoom);
        return {
            result,
            rankIndex,
            x: point.x,
            y: point.y,
        };
    });

    return buildScanClusters(projected, null, minSpacingPx).length > 1;
}

export function countGroupedWorkers(clusters: ScanMapCluster[]): number {
    return clusters.reduce((total, cluster) => total + (cluster.members.length > 1 ? cluster.members.length : 0), 0);
}
