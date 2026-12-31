export type UserRole = 'sex_worker' | 'sex_enjoyer';

export type VerificationStatus = 'unverified' | 'pending' | 'verified' | 'needs_review' | 'rejected';

export type WorkerAvailability = 'offline' | 'online' | 'busy';

export interface AuthUser {
    id: number;
    display_name: string;
    role: UserRole;
    is_admin: boolean;
    age: number;
}

export interface FlashMessages {
    status: string | null;
    error: string | null;
}

export interface SharedProps {
    name: string;
    auth: {
        user: AuthUser | null;
    };
    flash: FlashMessages;
    [key: string]: unknown;
}

export interface SexWorkerProfile {
    id: number;
    user_id: number;
    bio: string;
    verification_status: VerificationStatus;
    verification_locked_underage: boolean;
    verified_at: string | null;
    verified_birth_year: number | null;
    availability: WorkerAvailability;
    last_seen_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface Service {
    id: number;
    name: string;
    slug: string;
    active: boolean;
    sort_order: number;
}

export interface WorkerService {
    id: number;
    sex_worker_profile_id: number;
    service_id: number;
    rate_kes: number;
    note: string;
    active: boolean;
}

export interface GalleryPhoto {
    id: number;
    url: string;
    mime_type: string;
    is_cover: boolean;
    sort_order: number;
}

export interface WorkerDashboardChecklist {
    has_display_name: boolean;
    has_cover_photo: boolean;
    enabled_services_count: number;
    gallery_photos_count: number;
}

export interface OnlineReadiness {
    ready: boolean;
    missing: string[];
}

export interface ScanServiceSummary {
    service_id: number;
    name: string;
    rate_kes: number;
}

export interface ScanResultCard {
    worker_id: number;
    display_name: string;
    age: number;
    cover_photo_url: string | null;
    approximate_distance_km: number;
    distance_label: string;
    zone_lat: number;
    zone_lng: number;
    zone_radius_m: number;
    min_rate_kes: number | null;
    services: ScanServiceSummary[];
    rating_average: number | null;
    rating_count: number;
}

export interface ScanFilters {
    lat: number | null;
    lng: number | null;
    radius_km: number;
    service_id: number | null;
    max_rate_kes: number | null;
}

export interface DiscoveredWorkerService {
    service_id: number;
    name: string;
    slug: string;
    rate_kes: number;
    note: string;
}

export interface DiscoveredWorkerProfile {
    worker_id: number;
    display_name: string;
    age: number;
    bio: string;
    availability: WorkerAvailability;
    approximate_distance_km: number | null;
    distance_label: string | null;
    gallery_photos: GalleryPhoto[];
    services: DiscoveredWorkerService[];
    rating_average: number | null;
    rating_count: number;
}
