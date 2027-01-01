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
    worker_availability: WorkerAvailability | null;
    worker_heartbeat_interval_seconds: number;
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
    poke_eligibility: PokeEligibility;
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

export interface RatingView {
    id: number;
    rater_display_name: string;
    score: number;
    comment: string;
    created_at: string;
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
    ratings: RatingView[];
}

export type PokeStatus = 'pending' | 'accepted' | 'declined' | 'withdrawn' | 'expired';

export type ConversationStatus = 'open' | 'closed' | 'blocked';

export type ReportReason =
    | 'harassment'
    | 'safety_concern'
    | 'fake_profile'
    | 'underage_concern'
    | 'scam_or_fraud'
    | 'other';

export type ReportStatus = 'open' | 'resolved' | 'dismissed';

export interface AdminReportItem {
    id: number;
    reporter_id: number;
    reporter_display_name: string;
    reporter_role: UserRole;
    reported_id: number;
    reported_display_name: string;
    reported_role: UserRole;
    reported_suspended_at: string | null;
    conversation_id: number | null;
    link_up_id: number | null;
    reason: ReportReason;
    details: string;
    status: ReportStatus;
    reviewed_by_id: number | null;
    reviewed_by_display_name: string | null;
    reviewed_at: string | null;
    resolution_note: string;
    created_at: string;
}

export interface AdminPendingVerificationItem {
    profile_id: number;
    user_id: number;
    display_name: string;
    age: number;
    verification_provider_ref: string | null;
    created_at: string;
    updated_at: string;
}

export interface AdminVerificationReviewItem {
    id: number;
    sex_worker_profile_id: number;
    worker_user_id: number;
    worker_display_name: string;
    reviewer_id: number;
    reviewer_display_name: string;
    decision: VerificationStatus;
    note: string;
    created_at: string;
}

export interface AdminSuspendedUserItem {
    id: number;
    display_name: string;
    role: UserRole;
    suspended_at: string;
}

export interface PokeEligibility {
    can_poke: boolean;
    code: 'ready' | 'open_conversation' | 'pending_poke' | 'decline_cooldown' | 'worker_unavailable' | 'blocked';
    reason: string;
    existing_conversation_id: number | null;
    pending_poke_id: number | null;
    cooldown_ends_at: string | null;
}

export interface ServiceBundleItem {
    service_id: number;
    service_name: string;
    listed_rate_kes: number;
}

export interface ServiceBundle {
    id: number;
    listed_total_kes: number;
    items: ServiceBundleItem[];
}

export interface SentPokeItem {
    id: number;
    worker_id: number;
    worker_display_name: string;
    worker_availability: WorkerAvailability;
    service_bundle: ServiceBundle | null;
    note: string;
    status: PokeStatus;
    expires_at: string;
    responded_at: string | null;
    created_at: string;
    conversation_id: number | null;
}

export interface IncomingPokeItem {
    id: number;
    enjoyer_id: number;
    display_name: string;
    age: number;
    rating_average: number | null;
    rating_count: number;
    completed_link_ups_count: number;
    en_route_cancellations_count: number;
    service_bundle: ServiceBundle | null;
    note: string;
    status: PokeStatus;
    expires_at: string;
    responded_at: string | null;
    created_at: string;
    conversation_id: number | null;
}

export interface ConversationListItem {
    id: number;
    status: ConversationStatus;
    counterpart_id: number;
    counterpart_display_name: string;
    counterpart_role: UserRole;
    service_bundle: ServiceBundle | null;
    last_message_body: string | null;
    last_message_sender_display_name: string | null;
    last_message_at: string | null;
    closed_at: string | null;
    updated_at: string;
}

export interface ConversationCounterpart {
    id: number;
    display_name: string;
    role: UserRole;
}

export interface ConversationPokeContext {
    id: number;
    service_bundle: ServiceBundle | null;
    note: string;
    created_at: string;
}

export interface ConversationDetail {
    id: number;
    worker_id: number;
    enjoyer_id: number;
    status: ConversationStatus;
    closed_by_id: number | null;
    closed_at: string | null;
    grace_closes_at: string | null;
    created_at: string;
    updated_at: string;
    counterpart: ConversationCounterpart;
    poke: ConversationPokeContext;
}

export type LinkUpStatus =
    | 'proposed'
    | 'confirmed'
    | 'en_route'
    | 'arrived'
    | 'completed'
    | 'declined'
    | 'withdrawn'
    | 'cancelled';

export interface MyRatingSummary {
    id: number;
    score: number;
    comment: string;
    created_at: string;
}

export interface LinkUpItem {
    id: number;
    conversation_id: number;
    proposer_id: number;
    worker_id: number;
    enjoyer_id: number;
    service_bundle: ServiceBundle;
    agreed_rate_kes: number;
    meeting_note: string;
    status: LinkUpStatus;
    cancelled_by_id: number | null;
    cancelled_while_en_route: boolean;
    confirmed_at: string | null;
    en_route_at: string | null;
    arrived_at: string | null;
    completed_at: string | null;
    cancelled_at: string | null;
    location_sharing_active: boolean;
    location_sharing_started_at: string | null;
    can_rate: boolean;
    my_rating: MyRatingSummary | null;
    created_at: string;
    updated_at: string;
}

export interface LinkUpServiceOption {
    id: number;
    name: string;
    slug: string;
    listed_rate_kes: number;
}

export interface MessageItem {
    id: number;
    conversation_id: number;
    sender_id: number;
    sender_display_name: string;
    body: string;
    created_at: string;
}

export interface PokeCreatedPayload {
    id: number;
    enjoyer_id: number;
    display_name: string;
    age: number;
    rating_average: number | null;
    rating_count: number;
    completed_link_ups_count: number;
    en_route_cancellations_count: number;
    service_bundle: ServiceBundle | null;
    note: string;
    status: PokeStatus;
    expires_at: string;
    created_at: string;
}

export interface PokeUpdatedPayload {
    id: number;
    status: PokeStatus;
    conversation_id: number | null;
    responded_at: string | null;
}

export interface MessageSentPayload {
    id: number;
    conversation_id: number;
    sender_id: number;
    sender_display_name: string;
    body: string;
    created_at: string;
}

export interface ConversationClosedPayload {
    conversation_id: number;
    status: ConversationStatus;
    closed_by_id: number | null;
    closed_at: string | null;
}

export interface LinkUpUpdatedPayload extends Omit<LinkUpItem, 'can_rate' | 'my_rating'> {
    worker_availability: WorkerAvailability;
    conversation_grace_closes_at: string | null;
}

export interface LinkUpLocationSnapshot {
    link_up_id: number;
    active: boolean;
    location_sharing_started_at: string | null;
    live_lat: number | null;
    live_lng: number | null;
    live_updated_at: string | null;
    fallback_pin_lat: number | null;
    fallback_pin_lng: number | null;
}

export interface LinkUpLocationUpdatedPayload {
    link_up_id: number;
    live_lat: number | null;
    live_lng: number | null;
    live_updated_at: string | null;
    fallback_pin_lat: number | null;
    fallback_pin_lng: number | null;
}

export interface LinkUpLocationStoppedPayload {
    link_up_id: number;
    conversation_id: number;
    reason: string;
}
