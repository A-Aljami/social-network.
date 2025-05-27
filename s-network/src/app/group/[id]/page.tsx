"use client";

import React, { useState, useEffect, useRef } from "react";
import { useRouter, useParams } from "next/navigation";
import { UserPlus, Users, LogOut, Loader2, User, Send, MessageSquare, Calendar, FileText, Smile } from "../../components/icons";
import Link from "next/link";
import dynamic from 'next/dynamic';

// Import the EventsTab component
const EventsTab = dynamic(() => import('./EventsTab'), {
  ssr: false,
  loading: () => <div className="h-full w-full flex justify-center items-center py-12"><Loader2 className="h-8 w-8 animate-spin text-gray-500" /></div>
});

interface Group {
  id: number;
  title: string;
  description: string;
  creator_id: number;
  created_at: string;
  member_count: number;
}

interface GroupMember {
  id: number;
  group_id: number;
  user_id: number;
  is_admin: boolean;
  joined_at: string;
  username: string;
  role: string; // "creator", "admin", or "member"
  first_name: string;
  last_name: string;
}

interface User {
  id: number;
  email: string;
  first_name: string;
  last_name: string;
  nickname?: string;
}

interface ChatMessage {
  id: number;
  content: string;
  sender_id: number;
  username: string;
  timestamp: string;
  type?: string; // Added type for system messages
}

interface GroupJoinRequest {
  id: number;
  group_id: number;
  user_id: number;
  requested_at: string;
  status: string;
  username: string;
  first_name: string;
  last_name: string;
  group_name?: string;
}



// Define available tabs
type TabType = 'details' | 'chat' | 'posts' | 'events' | 'requests' | 'invitations';

// Dynamically import the emoji picker to avoid SSR issues
const EmojiPicker = dynamic(() => import('emoji-picker-react'), {
  ssr: false,
  loading: () => <div className="h-8 w-8 animate-pulse bg-gray-100 rounded-full" />
});

export default function GroupDetails() {
  const router = useRouter();
  const params = useParams();
  const groupId = params.id;
  const [activeTab, setActiveTab] = useState<TabType>('details');
  const [group, setGroup] = useState<Group | null>(null);
  const [members, setMembers] = useState<GroupMember[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [isMember, setIsMember] = useState(false);
  const [isAdmin, setIsAdmin] = useState(false);
  const [showInviteModal, setShowInviteModal] = useState(false);
  const [availableUsers, setAvailableUsers] = useState<User[]>([]);
  const [selectedUserId, setSelectedUserId] = useState<number | null>(null);
  const [inviteLoading, setInviteLoading] = useState(false);
  const [inviteSuccess, setInviteSuccess] = useState<string | null>(null);
  const [joinRequests, setJoinRequests] = useState<GroupJoinRequest[]>([]);
  const [pendingInvitations, setPendingInvitations] = useState<any[]>([]);
  const [isLoadingRequests, setIsLoadingRequests] = useState(false);
  const [isLoadingInvitations, setIsLoadingInvitations] = useState(false);
  const [requestActionLoading, setRequestActionLoading] = useState<number | null>(null);
  const [invitationActionLoading, setInvitationActionLoading] = useState<number | null>(null);
  const [creatorUsername, setCreatorUsername] = useState<string>("");
  const [eventNotificationCount, setEventNotificationCount] = useState(0);

  // Chat state
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [newMessage, setNewMessage] = useState('');
  const [wsRef, setWsRef] = useState<WebSocket | null>(null);
  const [isLoadingChat, setIsLoadingChat] = useState(false);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const [showEmojiPicker, setShowEmojiPicker] = useState(false);
  const [userId, setUserId] = useState<number | null>(null); // Added userId state
  
  // Add notification WebSocket ref
  const notificationWsRef = useRef<WebSocket | null>(null);
  const [notificationWsConnected, setNotificationWsConnected] = useState(false);

  // Helper function to check authentication
  const checkAuthentication = async () => {
    try {
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/auth/check`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        console.error('Authentication check failed:', response.status);
        return false;
      }
      
      const data = await response.json();
      return data.authenticated === true;
    } catch (err) {
      console.error('Error checking authentication:', err);
      return false;
    }
  };

  const fetchGroupMembers = async () => {
    try {
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group/${groupId}/members`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      setMembers(data);
    } catch (err) {
      console.error("Failed to fetch group members:", err);
      setError("Failed to load group members.");
    }
  };

  const fetchJoinRequests = async () => {
    try {
      setIsLoadingRequests(true);
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group/${groupId}/requests`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      setJoinRequests(Array.isArray(data) ? data : []);
    } catch (err) {
      console.error("Failed to fetch join requests:", err);
      setError("Failed to load join requests.");
    } finally {
      setIsLoadingRequests(false);
    }
  };

  const fetchPendingInvitations = async () => {
    try {
      setIsLoadingInvitations(true);
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group/${groupId}/pending-invitations`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      setPendingInvitations(Array.isArray(data) ? data : []);
    } catch (err) {
      console.error("Failed to fetch pending invitations:", err);
      setError("Failed to load pending invitations.");
    } finally {
      setIsLoadingInvitations(false);
    }
  };

  // Add notification WebSocket connection
  const connectToNotificationsWS = () => {
    // Close existing connection if any
    if (notificationWsRef.current && notificationWsRef.current.readyState === WebSocket.OPEN) {
      notificationWsRef.current.close();
    }

    const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
    
    try {
      const ws = new WebSocket(`ws://${backendUrl.replace(/^https?:\/\//, '')}/api/notifications/ws`);
      notificationWsRef.current = ws;

      ws.onopen = () => {
        console.log("Group Details: Notifications WebSocket connected");
        setNotificationWsConnected(true);
      };

      ws.onmessage = (event) => {
        try {
          const notification = JSON.parse(event.data);
          
          // Handle different notification types
          if (notification.type === "invitation_update" && isAdmin && 
              notification.content && notification.content.group_id === parseInt(groupId as string)) {
            console.log("Received invitation update notification:", notification);
            // Refresh pending invitations
            fetchPendingInvitations();
          }
        } catch (err) {
          console.error("Error parsing notification:", err);
        }
      };

      ws.onerror = (error) => {
        console.log("WebSocket error:", error);
        setNotificationWsConnected(false);
      };

      ws.onclose = (event) => {
        console.log("Notifications WebSocket closed with code:", event.code);
        setNotificationWsConnected(false);
        
        // Try to reconnect after a delay if not closed cleanly (codes 1000 and 1001 are clean closes)
        if (document.visibilityState !== "hidden" && event.code !== 1000 && event.code !== 1001) {
          console.log("Scheduling WebSocket reconnection");
          setTimeout(() => {
            if (document.visibilityState !== "hidden") {
              connectToNotificationsWS();
            }
          }, 3000);
        }
      };
    } catch (err) {
      console.error("Failed to create WebSocket connection:", err);
      setNotificationWsConnected(false);
      
      // Try to reconnect after a delay
      setTimeout(() => {
        if (document.visibilityState !== "hidden") {
          connectToNotificationsWS();
        }
      }, 5000);
    }
  };

  useEffect(() => {
    const fetchGroupDetails = async () => {
      try {
        const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
        const response = await fetch(`${backendUrl}/api/group/${groupId}`, {
          credentials: "include",
        });
        
        if (!response.ok) {
          if (response.status === 404) {
            router.push("/group");
            return;
          }
          throw new Error(`HTTP error! Status: ${response.status}`);
        }
        
        const data = await response.json();
        setGroup(data.group);
        setCreatorUsername(data.creator_username || "Unknown");
        setIsMember(data.is_member);
        setIsAdmin(data.is_admin);
        setUserId(data.user_id); // Set userId
        
        // If user is a member, fetch members and event notifications
        if (data.is_member) {
          fetchGroupMembers();
          // fetchEventNotifications();
        }
        
        // If user is an admin, fetch join requests and pending invitations
        if (data.is_admin) {
          fetchJoinRequests();
          fetchPendingInvitations();
          connectToNotificationsWS(); // Connect to notification WebSocket for admins
        }
        
        setIsLoading(false);
      } catch (err) {
        console.error("Failed to fetch group details:", err);
        setError("Failed to load group details. Please try again later.");
        setIsLoading(false);
      }
    };

    fetchGroupDetails();
    
    // Add visibility change handler to reconnect WebSocket when tab becomes visible
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'visible' && isAdmin) {
        // If the notification WebSocket is not connected, reconnect it
        if (!notificationWsRef.current || notificationWsRef.current.readyState !== WebSocket.OPEN) {
          console.log('Page became visible, reconnecting notification WebSocket');
          connectToNotificationsWS();
        }
        
        // Also refresh data when page becomes visible
        fetchPendingInvitations();
      }
    };
    
    document.addEventListener('visibilitychange', handleVisibilityChange);

    return () => {
      // Clean up WebSocket connections
      if (notificationWsRef.current) {
        notificationWsRef.current.close();
      }
      
      // Remove event listener
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    };
  }, [groupId, router, isAdmin]);

  // Fetch event notifications count
  // const fetchEventNotifications = async () => {
  //   try {
  //     const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
  //     const response = await fetch(`${backendUrl}/api/event-notifications`, {
  //       credentials: "include",
  //     });
      
  //     if (!response.ok) {
  //       console.log(`Failed to fetch event notifications: ${response.status}`);
  //       return;
  //     }
      
  //     const data = await response.json();
  //     setEventNotificationCount(data.count || 0);
  //   } catch (err) {
  //     console.error("Failed to fetch event notifications:", err);
  //     // Don't set error state to avoid disrupting UI
  //   }
  // };

  // Setup WebSocket for chat
  useEffect(() => {
    if (activeTab === 'chat' && isMember && groupId) {
      // Load previous messages
      fetchChatMessages();
      
      // Connect to WebSocket for group chat
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
      try {
        // Convert HTTP URL to WebSocket URL properly
        const wsUrl = backendUrl.replace(/^http/, 'ws');
        const ws = new WebSocket(`${wsUrl}/api/group/${groupId}/chat`);
        
        ws.onopen = () => {
          console.log('Group chat WebSocket connected');
          setWsRef(ws);
        };
        
        ws.onmessage = (event) => {
          try {
            const message = JSON.parse(event.data);
            if (message.type === 'chat' || message.type === 'system') {
              setMessages(prevMessages => [...prevMessages, message]);
              // Scroll to bottom
              messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
            }
          } catch (err) {
            console.error('Error parsing message:', err);
          }
        };
        
        ws.onerror = (error) => {
          console.error('WebSocket error:', error);
          setError('Chat connection error. Please try refreshing the page.');
        };
        
        ws.onclose = (event) => {
          console.log('Group chat WebSocket closed with code:', event.code);
          setWsRef(null);
          
          // Try to reconnect if this wasn't a clean close and the tab is visible
          if (activeTab === 'chat' && document.visibilityState !== "hidden" && 
              event.code !== 1000 && event.code !== 1001) {
            console.log("Scheduling chat WebSocket reconnection");
            setTimeout(() => {
              if (activeTab === 'chat' && document.visibilityState !== "hidden") {
                // Force a re-render of this effect by changing a dependency
                setActiveTab('chat');
              }
            }, 3000);
          }
        };
        
        // Cleanup on unmount or tab change
        return () => {
          if (ws && ws.readyState !== WebSocket.CLOSED) {
            ws.close();
          }
        };
      } catch (err) {
        console.error("Failed to create chat WebSocket connection:", err);
        setError('Failed to connect to chat. Please try refreshing the page.');
        
        // Try to reconnect after some time
        setTimeout(() => {
          if (activeTab === 'chat' && document.visibilityState !== "hidden") {
            setActiveTab('details');
            setTimeout(() => setActiveTab('chat'), 100);
          }
        }, 5000);
        
        // Return empty cleanup function
        return () => {};
      }
    }
  }, [activeTab, isMember, groupId]);

  const fetchChatMessages = async () => {
    try {
      setIsLoadingChat(true);
      
      // Check authentication first
      const isAuthenticated = await checkAuthentication();
      if (!isAuthenticated) {
        console.error('User is not authenticated, cannot fetch chat messages');
        setMessages([]);
        setError('Please log in to view chat messages.');
        return;
      }
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
      console.log(`Fetching chat messages for group ${groupId}`);
      console.log(`Request URL: ${backendUrl}/api/group/${groupId}/messages`);
      
      const response = await fetch(`${backendUrl}/api/group/${groupId}/messages`, {
        credentials: "include",
        headers: {
          "Accept": "application/json",
          "Content-Type": "application/json"
        }
      });
      
      console.log(`Response status: ${response.status}`);
      console.log(`Response headers:`, Object.fromEntries([...response.headers.entries()]));
      
      if (!response.ok) {
        const errorText = await response.text();
      
        // if (response.status === 401) {
        //   console.error('Authentication failed - user may need to log in again');
        //   // Don't throw error for 401, just set empty messages
        //   // setMessages([]);
        //   return;
        // }
        
        throw new Error(`HTTP error! Status: ${response.status}, Body: ${errorText}`);
      }
      
      const data = await response.json();
      console.log(`Received ${Array.isArray(data) ? data.length : 0} messages`);
      setMessages(Array.isArray(data) ? data : []);
    } catch (err) {
      console.error('Failed to fetch chat messages:', err);
      // Don't show error for authentication issues, just log them
      if (err.message && !err.message.includes('401')) {
        setError('Failed to load chat history. Please try refreshing the page.');
      }
    } finally {
      setIsLoadingChat(false);
    }
  };

  const sendMessage = (e?: React.FormEvent) => {
    e?.preventDefault();
    
    if (!wsRef || wsRef.readyState !== WebSocket.OPEN || !newMessage.trim()) {
      return;
    }
    
    const messageData = {
      type: 'chat',
      content: newMessage,
      group_id: Number(groupId)
    };
    
    try {
      wsRef.send(JSON.stringify(messageData));
      setNewMessage('');
    } catch (err) {
      console.error('Error sending message:', err);
      setError('Failed to send message. Please try refreshing the page.');
      
      // If sending failed, try to reconnect
      if (wsRef.readyState !== WebSocket.OPEN) {
        setWsRef(null);
        // Force reconnection
        setActiveTab('details');
        setTimeout(() => setActiveTab('chat'), 100);
      }
    }
  };

  const fetchAvailableUsers = async () => {
    try {
      // Use our new endpoint to fetch available users
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group/${groupId}/available-users`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      setAvailableUsers(data);
    } catch (err) {
      console.error("Failed to fetch available users:", err);
      setError("Failed to load available users to invite.");
    }
  };

  const handleInviteUser = async () => {
    if (!selectedUserId) {
      setError("Please select a user to invite");
      return;
    }
    
    setInviteLoading(true);
    setError(null);
    setInviteSuccess(null);
    
    try {
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group/${groupId}/invite`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        credentials: "include",
        body: JSON.stringify({ user_id: selectedUserId }),
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      setInviteSuccess("User has been invited to the group");
      setSelectedUserId(null);
      setShowInviteModal(false);
      
      // Refresh the member list after a short delay
      setTimeout(() => {
        setInviteSuccess(null);
      }, 3000);
    } catch (err) {
      console.error("Failed to invite user:", err);
      setError("Failed to invite user. Please try again.");
    } finally {
      setInviteLoading(false);
    }
  };

  const handleLeaveGroup = async () => {
    if (!confirm("Are you sure you want to leave this group?")) {
      return;
    }
    
    try {
      setIsLoading(true);
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group/${groupId}/leave`, {
        method: "POST",
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      // Redirect to groups page
      router.push("/group");
    } catch (err) {
      console.error("Failed to leave group:", err);
      setError("Failed to leave group. Please try again.");
      setIsLoading(false);
    }
  };

  const handleJoinRequest = async (requestId: number, status: 'accept' | 'decline') => {
    try {
      setRequestActionLoading(requestId);
      setError(null);
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const response = await fetch(`${backendUrl}/api/group-requests/${requestId}/${status}`, {
        method: "POST",
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      // Update the join requests list
      fetchJoinRequests();
      // If accepting a user, also refresh members list
      if (status === 'accept') {
        fetchGroupMembers();
      }
      
    } catch (err) {
      console.error(`Failed to ${status} join request:`, err);
      setError(`Failed to ${status} the join request. Please try again.`);
    } finally {
      setRequestActionLoading(null);
    }
  };

  const handleInvitationResponse = async (invitationId: number, decision: 'approve' | 'decline') => {
    try {
      setInvitationActionLoading(invitationId);
      setError(null);
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
      // Use correct endpoint for admin approval/decline of invitations
      const response = await fetch(`${backendUrl}/api/group-admin-invitations/${invitationId}/${decision}`, {
        method: "POST",
        credentials: "include",
      });
      
      if (!response.ok) {
        // Try to get error details from response
        let errorMessage = `HTTP error! Status: ${response.status}`;
        try {
          const errorData = await response.text();
          if (errorData) {
            errorMessage = errorData;
          }
        } catch (parseError) {
          console.error('Failed to parse error response:', parseError);
        }
        throw new Error(errorMessage);
      }
      
      // Show success message
      setInviteSuccess(
        decision === 'approve' 
          ? "Invitation approved successfully." 
          : "Invitation declined successfully."
      );
      
      // Clear success message after a delay
      setTimeout(() => {
        setInviteSuccess(null);
      }, 3000);
      
      // Update the pending invitations list
      fetchPendingInvitations();
      
    } catch (err) {
      console.error(`Failed to ${decision} invitation:`, err);
      setError(`Failed to ${decision} the invitation. ${err.message || 'Please try again.'}`);
    } finally {
      setInvitationActionLoading(null);
    }
  };

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
      </div>
    );
  }

  if (!group) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="text-center">
          <h2 className="text-2xl font-bold text-gray-800 mb-4">Group not found</h2>
          <Link 
            href="/group" 
            className="inline-flex items-center px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700"
          >
            Back to Groups
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-gray-50 pb-12">
            <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
                {/* Group Header */}
                <div className="bg-white rounded-lg shadow-sm p-6 mb-8">
          <div className="flex flex-col md:flex-row justify-between items-start md:items-center">
            <div className="mb-4 md:mb-0">
              <div className="flex items-center">
                <div className="w-16 h-16 bg-indigo-100 rounded-full flex items-center justify-center text-indigo-600 font-semibold text-2xl mr-4">
                  {group.title.charAt(0)}
                </div>
                <div>
                  <h1 className="text-3xl font-bold text-gray-900">{group.title}</h1>
                  <p className="text-gray-500 mt-1">
                    {group.member_count} {group.member_count === 1 ? "member" : "members"} 
                    • Created by <span className="font-medium">{creatorUsername}</span>
                  </p>
                </div>
              </div>
            </div>
            
            <div className="flex flex-wrap gap-3">
              {isMember && (
                <button
                  onClick={() => {
                    setShowInviteModal(true);
                    fetchAvailableUsers();
                  }}
                  className="inline-flex items-center px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700"
                >
                  <UserPlus className="h-5 w-5 mr-2" />
                  Invite Members
                </button>
              )}
              
              {isMember && (
                <button
                  onClick={handleLeaveGroup}
                  className="inline-flex items-center px-4 py-2 bg-white border border-gray-300 text-gray-700 rounded-md hover:bg-gray-50"
                >
                  <LogOut className="h-5 w-5 mr-2" />
                  Leave Group
                </button>
              )}
              
                        <Link
                            href="/group"
                className="inline-flex items-center px-4 py-2 bg-gray-200 text-gray-800 rounded-md hover:bg-gray-300"
                        >
                            Back to Groups
                        </Link>
            </div>
          </div>
          
          {group.description && (
            <div className="mt-6 border-t pt-6">
              <h3 className="text-lg font-medium text-gray-900 mb-2">About this group</h3>
              <p className="text-gray-600">{group.description}</p>
            </div>
          )}
        </div>
        
        {error && (
          <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative mb-6">
            {error}
          </div>
        )}
        
        {inviteSuccess && (
          <div className="bg-green-100 border border-green-400 text-green-700 px-4 py-3 rounded relative mb-6">
            {inviteSuccess}
          </div>
        )}

        {/* Non-member message */}
        {!isMember && (
          <div className="bg-yellow-50 border border-yellow-100 rounded-lg p-6 text-center">
            <h2 className="text-xl font-semibold text-yellow-800 mb-2">You are not a member of this group</h2>
            <p className="text-yellow-700 mb-4">You need to be invited by an admin to join this group.</p>
          </div>
        )}
        
        {/* Navigation Tabs */}
        {isMember && (
          <div className="bg-white rounded-lg shadow-sm mb-6">
            <div className="border-b">
              <nav className="flex">
                <button
                  onClick={() => setActiveTab('details')}
                  className={`px-6 py-4 text-sm font-medium ${
                    activeTab === 'details'
                      ? 'border-b-2 border-indigo-500 text-indigo-600'
                      : 'text-gray-500 hover:text-gray-700 hover:border-gray-300'
                  }`}
                >
                  <Users className="h-5 w-5 mr-2 inline-block" />
                  Members
                </button>
                
                {isAdmin && (
                  <button
                    onClick={() => {
                      setActiveTab('requests');
                      fetchJoinRequests();
                    }}
                    className={`px-6 py-4 text-sm font-medium ${
                      activeTab === 'requests'
                        ? 'border-b-2 border-indigo-500 text-indigo-600'
                        : 'text-gray-500 hover:text-gray-700 hover:border-gray-300'
                    }`}
                  >
                    <UserPlus className="h-5 w-5 mr-2 inline-block" />
                    Requests
                    {joinRequests.length > 0 && (
                      <span className="ml-2 bg-indigo-100 text-indigo-800 text-xs font-semibold px-2 py-0.5 rounded-full">
                        {joinRequests.length}
                      </span>
                    )}
                  </button>
                )}

                {isAdmin && (
                  <button
                    onClick={() => {
                      setActiveTab('invitations');
                      fetchPendingInvitations();
                    }}
                    className={`px-6 py-4 text-sm font-medium ${
                      activeTab === 'invitations'
                        ? 'border-b-2 border-indigo-500 text-indigo-600'
                        : 'text-gray-500 hover:text-gray-700 hover:border-gray-300'
                    }`}
                  >
                    <UserPlus className="h-5 w-5 mr-2 inline-block" />
                    Pending Invitations
                    {pendingInvitations.length > 0 && (
                      <span className="ml-2 bg-indigo-100 text-indigo-800 text-xs font-semibold px-2 py-0.5 rounded-full">
                        {pendingInvitations.length}
                      </span>
                    )}
                  </button>
                )}
                
                <button
                  onClick={() => setActiveTab('chat')}
                  className={`px-6 py-4 text-sm font-medium ${
                    activeTab === 'chat'
                      ? 'border-b-2 border-indigo-500 text-indigo-600'
                      : 'text-gray-500 hover:text-gray-700 hover:border-gray-300'
                  }`}
                >
                  <MessageSquare className="h-5 w-5 mr-2 inline-block" />
                  Public Chat
                </button>
                
                <button
                  onClick={() => setActiveTab('posts')}
                  className={`px-6 py-4 text-sm font-medium ${
                    activeTab === 'posts'
                      ? 'border-b-2 border-indigo-500 text-indigo-600'
                      : 'text-gray-500 hover:text-gray-700 hover:border-gray-300'
                  }`}
                >
                  <FileText className="h-5 w-5 mr-2 inline-block" />
                  Posts
                </button>
                
                <button
                  onClick={() => setActiveTab('events')}
                  className={`px-6 py-4 text-sm font-medium relative ${
                    activeTab === 'events'
                      ? 'border-b-2 border-indigo-500 text-indigo-600'
                      : 'text-gray-500 hover:text-gray-700 hover:border-gray-300'
                  }`}
                >
                  <Calendar className="h-5 w-5 mr-2 inline-block" />
                  Events
                  {eventNotificationCount > 0 && (
                    <span className="absolute -top-1 -right-1 bg-red-500 text-white text-xs font-bold rounded-full min-w-[1.25rem] h-5 px-1 flex items-center justify-center">
                      {eventNotificationCount > 99 ? '99+' : eventNotificationCount}
                    </span>
                  )}
                </button>
              </nav>
              
            </div>
          </div>
        )}
        
        {/* Tab Content */}
        {isMember && (
          <div className="bg-white rounded-lg shadow-sm p-6">
            {/* Members Tab */}
            {activeTab === 'details' && (
              <div>
                <div className="flex items-center mb-6">
                  <Users className="h-6 w-6 text-gray-500 mr-2" />
                  <h2 className="text-xl font-semibold text-gray-900">Members</h2>
                    </div>
                
                <div className="divide-y">
                  {members.length === 0 ? (
                    <p className="text-gray-500 py-4">No members found</p>
                  ) : (
                    members.map((member) => (
                      <div key={member.id} className="flex items-center justify-between py-4">
                        <div className="flex items-center">
                          <div className="h-10 w-10 rounded-full bg-gray-200 flex items-center justify-center mr-3">
                            {member.first_name ? member.first_name.charAt(0) : 'U'}
                          </div>
                          <div>
                            <p className="font-medium text-gray-900">
                              {member.first_name} {member.last_name}
                              {member.username !== `${member.first_name} ${member.last_name}` && 
                               ` (${member.username})`}
                            </p>
                            <div className="mt-1">
                              {member.role === "creator" && (
                                <span className="text-xs bg-yellow-100 text-yellow-800 px-2 py-1 rounded-full mr-2">
                                  Creator
                                </span>
                              )}
                              {(member.role === "admin" || member.is_admin) && (
                                <span className="text-xs bg-indigo-100 text-indigo-800 px-2 py-1 rounded-full">
                                  Admin
                                </span>
                              )}
                              {member.role === "member" && !member.is_admin && (
                                <span className="text-xs bg-gray-100 text-gray-800 px-2 py-1 rounded-full">
                                  Member
                                </span>
                              )}
                            </div>
                          </div>
                        </div>
                        <div className="text-sm text-gray-500">
                          Joined {new Date(member.joined_at).toLocaleDateString()}
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>
            )}
            
            {/* Join Requests Tab */}
            {activeTab === 'requests' && isAdmin && (
              <div>
                <div className="flex items-center mb-6">
                  <UserPlus className="h-6 w-6 text-gray-500 mr-2" />
                  <h2 className="text-xl font-semibold text-gray-900">Join Requests</h2>
                </div>
                
                {isLoadingRequests ? (
                  <div className="flex justify-center py-8">
                    <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
                  </div>
                ) : joinRequests.length === 0 ? (
                  <div className="text-center py-8 text-gray-500">
                    No pending join requests
                  </div>
                ) : (
                  <div className="space-y-4">
                    {joinRequests.map((request) => (
                      <div key={request.id} className="border rounded-lg p-4 flex items-center justify-between">
                        <div>
                          <div className="flex items-center">
                            <div className="h-10 w-10 rounded-full bg-gray-200 flex items-center justify-center mr-3">
                              {request.first_name ? request.first_name.charAt(0) : 'U'}
                            </div>
                            <div>
                              <p className="font-medium text-gray-900">
                                {request.first_name} {request.last_name}
                                {request.username !== `${request.first_name} ${request.last_name}` && 
                                 ` (${request.username})`}
                              </p>
                              <p className="text-sm text-gray-500">
                                Requested {new Date(request.requested_at).toLocaleDateString()}
                              </p>
                            </div>
                          </div>
                        </div>
                        <div className="flex gap-2">
                          <button
                            onClick={() => handleJoinRequest(request.id, 'decline')}
                            disabled={requestActionLoading === request.id}
                            className="px-3 py-2 bg-white border border-red-300 text-red-700 rounded-md hover:bg-red-50 disabled:opacity-50"
                          >
                            {requestActionLoading === request.id ? (
                              <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                              "Decline"
                            )}
                          </button>
                          <button
                            onClick={() => handleJoinRequest(request.id, 'accept')}
                            disabled={requestActionLoading === request.id}
                            className="px-3 py-2 bg-green-600 text-white rounded-md hover:bg-green-700 disabled:opacity-50"
                          >
                            {requestActionLoading === request.id ? (
                              <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                              "Accept"
                            )}
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
            
            {/* Pending Invitations Tab */}
            {activeTab === 'invitations' && isAdmin && (
              <div>
                <div className="flex items-center mb-6">
                  <UserPlus className="h-6 w-6 text-gray-500 mr-2" />
                  <h2 className="text-xl font-semibold text-gray-900">Pending Invitations</h2>
                </div>
                
                {isLoadingInvitations ? (
                  <div className="flex justify-center py-8">
                    <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
                  </div>
                ) : pendingInvitations.length === 0 ? (
                  <div className="text-center py-8 text-gray-500">
                    No pending invitations
                  </div>
                ) : (
                  <div className="space-y-4">
                    {pendingInvitations.map((invitation) => (
                      <div key={invitation.id} className="border rounded-lg p-4 flex items-center justify-between">
                        <div>
                          <div className="flex items-center">
                            <div className="h-10 w-10 rounded-full bg-gray-200 flex items-center justify-center mr-3">
                              {invitation.invited_first_name ? invitation.invited_first_name.charAt(0) : 'U'}
                            </div>
                            <div>
                              <p className="font-medium text-gray-900">
                                {invitation.invited_first_name} {invitation.invited_last_name}
                                {invitation.invited_username !== `${invitation.invited_first_name} ${invitation.invited_last_name}` && 
                                  ` (${invitation.invited_username})`}
                              </p>
                              <p className="text-sm text-gray-500">
                                Invited by <span className="font-medium">{invitation.inviter_first_name}</span> on {new Date(invitation.invited_at).toLocaleDateString()}
                              </p>
                            </div>
                          </div>
                        </div>
                        <div className="flex gap-2">
                          <button
                            onClick={() => handleInvitationResponse(invitation.id, 'decline')}
                            disabled={invitationActionLoading === invitation.id}
                            className="px-3 py-2 bg-white border border-red-300 text-red-700 rounded-md hover:bg-red-50 disabled:opacity-50"
                          >
                            {invitationActionLoading === invitation.id ? (
                              <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                              "Decline"
                            )}
                          </button>
                          <button
                            onClick={() => handleInvitationResponse(invitation.id, 'approve')}
                            disabled={invitationActionLoading === invitation.id}
                            className="px-3 py-2 bg-green-600 text-white rounded-md hover:bg-green-700 disabled:opacity-50"
                          >
                            {invitationActionLoading === invitation.id ? (
                              <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                              "Approve"
                            )}
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
            
            {/* Chat Tab */}
            {activeTab === 'chat' && (
              <div>
                <div className="flex items-center mb-6">
                  <MessageSquare className="h-6 w-6 text-gray-500 mr-2" />
                  <h2 className="text-xl font-semibold text-gray-900">Public Chat</h2>
                </div>

                <div className="border rounded-lg h-[calc(100vh-320px)] flex flex-col">
                  {/* Chat Messages */}
                  <div className="flex-1 overflow-y-auto p-4 space-y-4">
                    {isLoadingChat ? (
                      <div className="flex justify-center items-center h-full">
                        <Loader2 className="h-6 w-6 animate-spin text-gray-400" />
                      </div>
                    ) : messages.length === 0 ? (
                      <div className="flex justify-center items-center h-full text-gray-400">
                        No messages yet. Start the conversation!
                      </div>
                    ) : (
                      messages.map((message, index) => {
                        const isCurrentUser = message.sender_id === userId;
                        const isSystem = message.type === 'system';

                        if (isSystem) {
                          return (
                            <div key={`system-${index}`} className="text-center my-2">
                              <span className="bg-gray-100 text-gray-500 text-xs px-2 py-1 rounded-full">
                                {message.content}
                                {message.timestamp && (
                                  <span className="ml-2 text-gray-400">
                                    {new Date(message.timestamp).toLocaleTimeString([], {
                                      hour: '2-digit',
                                      minute: '2-digit',
                                    })}
                                  </span>
                                )}
                              </span>
                            </div>
                          );
                        }

                        return (
                          <div
                            key={message.id || `msg-${index}`}
                            className={`flex items-start mb-4 ${
                              isCurrentUser ? "justify-end" : "justify-start"
                            }`}
                          >
                            {!isCurrentUser && (
                              <div className="h-8 w-8 rounded-full bg-indigo-100 flex items-center justify-center text-indigo-700 mr-2">
                                {message.username?.charAt(0).toUpperCase() || '?'}
                              </div>
                            )}
                            <div
                              className={`max-w-[70%] ${
                                isCurrentUser
                                  ? "bg-indigo-500 text-white rounded-tl-lg rounded-tr-lg rounded-bl-lg"
                                  : "bg-gray-200 text-gray-800 rounded-tl-lg rounded-tr-lg rounded-br-lg"
                              } px-3 py-2 shadow-sm`}
                            >
                              {!isCurrentUser && (
                                <div className="font-semibold text-xs mb-1">
                                  {message.username || 'Unknown'}
                                </div>
                              )}
                              <div>{message.content}</div>
                              <div
                                className={`text-xs mt-1 ${
                                  isCurrentUser ? "text-indigo-100" : "text-gray-500"
                                }`}
                              >
                                {new Date(message.timestamp).toLocaleTimeString([], {
                                  hour: '2-digit',
                                  minute: '2-digit',
                                })}
                              </div>
                            </div>
                          </div>
                        );
                      })
                    )}
                    <div ref={messagesEndRef} />
                  </div>

                  {/* Chat Input */}
                  <div className="border-t p-3">
                    {error && (
                      <div className="bg-red-100 border border-red-400 text-red-700 px-3 py-2 rounded mb-3">
                        <p className="text-sm">{error}</p>
                      </div>
                    )}
                    <form onSubmit={sendMessage} className="flex gap-2 relative">
                      <div className="flex-grow flex items-center relative">
                        <input
                          type="text"
                          value={newMessage}
                          onChange={(e) => setNewMessage(e.target.value)}
                          placeholder="Type your message..."
                          className="w-full p-2 border rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                        />
                        <button
                          type="button"
                          className="emoji-btn absolute right-2 text-gray-500 hover:text-gray-700"
                          onClick={() => setShowEmojiPicker(!showEmojiPicker)}
                        >
                          <Smile className="h-5 w-5" />
                        </button>
                      </div>
                      <button
                        type="submit"
                        disabled={!newMessage.trim()}
                        className="bg-indigo-600 text-white px-4 py-2 rounded-md hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-indigo-500 disabled:bg-gray-300 disabled:cursor-not-allowed"
                      >
                        <Send className="h-5 w-5" />
                      </button>
                    </form>
                    {showEmojiPicker && (
                      <div className="absolute bottom-16 right-8 z-10">
                        <EmojiPicker
                          onEmojiClick={(emojiObject) => {
                            setNewMessage((prev) => prev + emojiObject.emoji);
                            setShowEmojiPicker(false);
                          }}
                        />
                      </div>
                    )}
                  </div>
                </div>
              </div>
            )}
            
            {/* Posts Tab */}
            {activeTab === 'posts' && (
              <div>
                <div className="flex items-center mb-6">
                  <FileText className="h-6 w-6 text-gray-500 mr-2" />
                  <h2 className="text-xl font-semibold text-gray-900">Posts</h2>
                </div>
                
                <div className="flex justify-center items-center h-64 border rounded-lg">
                  <div className="text-center">
                    <div className="text-gray-400 mb-2">Post functionality coming soon</div>
                        <button
                      className="px-4 py-2 bg-gray-200 text-gray-700 rounded-md hover:bg-gray-300"
                      onClick={() => alert('This feature is coming soon!')}
                    >
                      Create New Post
                        </button>
                  </div>
                </div>
              </div>
            )}
            
            {/* Events Tab */}
            {activeTab === 'events' && (
              <EventsTab 
                groupId={parseInt(groupId as string)} 
                isAdmin={isAdmin} 
                isMember={isMember}
                userId={userId}
              />
            )}
          </div>
        )}
      </div>
      
      {/* Invite Modal */}
      {showInviteModal && (
        <div className="fixed inset-0 bg-gray-600 bg-opacity-50 overflow-y-auto h-full w-full flex items-center justify-center z-50">
          <div className="relative bg-white rounded-lg shadow-xl max-w-md mx-auto p-6 w-full">
            <h2 className="text-2xl font-bold mb-4">Invite Members</h2>
            
            {!isAdmin && (
              <div className="bg-blue-50 text-blue-700 p-3 rounded-md mb-4">
                <p>As a regular member, your invitations will require admin approval before they are sent to users.</p>
              </div>
            )}
            
            {availableUsers.length === 0 ? (
              <p className="text-gray-500 mb-4">No users available to invite</p>
            ) : (
              <div className="mb-6">
                <label htmlFor="user" className="block text-sm font-medium text-gray-700 mb-1">
                  Select User to Invite
                </label>
                <select
                  id="user"
                  value={selectedUserId || ""}
                  onChange={(e) => setSelectedUserId(Number(e.target.value))}
                  className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                >
                  <option value="">Select a user...</option>
                  {availableUsers.map((user) => (
                    <option key={user.id} value={user.id}>
                      {user.nickname || `${user.first_name} ${user.last_name}`}
                    </option>
                  ))}
                </select>
              </div>
            )}
            
            <div className="flex justify-end space-x-3">
              <button
                type="button"
                onClick={() => {
                  setShowInviteModal(false);
                  setSelectedUserId(null);
                  setError(null);
                }}
                className="px-4 py-2 border border-gray-300 rounded-md text-gray-700 hover:bg-gray-50"
              >
                Cancel
              </button>
              <button
                onClick={handleInviteUser}
                disabled={inviteLoading || !selectedUserId || availableUsers.length === 0}
                className="px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-indigo-500 disabled:bg-gray-300 disabled:cursor-not-allowed"
              >
                {inviteLoading ? (
                  <span className="flex items-center">
                    <Loader2 className="animate-spin h-4 w-4 mr-2" />
                    Inviting...
                  </span>
                ) : (
                  "Send Invitation"
                )}
              </button>
                </div>
            </div>
        </div>
      )}
        </div>
    );
}


