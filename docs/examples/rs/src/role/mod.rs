//! Role aggregate, role identity and name values, events, and repository port.

pub mod events;
pub mod repository;
pub mod role;
pub mod role_id;
pub mod role_name;

pub use events::{RoleProvisioned, UserAssignedToRole};
pub use repository::RoleRepository;
pub use role::{Role, RoleError};
pub use role_id::RoleID;
pub use role_name::RoleName;
